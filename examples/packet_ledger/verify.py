"""Build and check the packet ledger against a seeded corpus of damaged packets."""
import argparse
import os
import random
import re
import shutil
import struct
import subprocess
from pathlib import Path
from tempfile import TemporaryFile

ROOT = Path(__file__).resolve().parent
SEED = 20261205
FULL_CASES_PER_GROUP = 128
QUICK_CASES_PER_GROUP = 16
BUILD_TIMEOUT = 120
RUN_TIMEOUT = 8
CHUNK_PAUSE_SECONDS = 0.025
HEADER = b"FB\x01"
RECORD = struct.Struct("<BBH")


def with_checksum(body):
    return body + bytes((sum(body) % 251,))


def valid_packet(rng):
    count = rng.choice((2, 3, 8, 15, 16, 32, 63, 64, rng.randint(2, 64)))
    ids = sorted(rng.sample(range(1, 256), count))
    records = b"".join(
        RECORD.pack(item, rng.randint(1, 255), rng.randrange(65536)) for item in ids
    )
    return with_checksum(HEADER + bytes((count,)) + records)


def replace_byte(packet, position, value):
    return packet[:position] + bytes((value,)) + packet[position + 1:]


def truncate(packet, rng):
    return packet[:rng.randrange(len(packet))]


def delete_interior(packet, rng):
    start = rng.randrange(1, len(packet) - 1)
    size = rng.randint(1, min(16, len(packet) - 1 - start))
    return packet[:start] + packet[start + size:]


def flip_bit(packet, rng):
    position = rng.randrange(len(packet))
    return replace_byte(packet, position, packet[position] ^ (1 << rng.randrange(8)))


def corrupt_bytes(packet, rng):
    changed = bytearray(packet)
    count = rng.randint(2, min(12, len(packet)))
    for position in rng.sample(range(len(packet)), count):
        changed[position] ^= rng.randint(1, 255)
    return bytes(changed)


def alter_length(packet, rng):
    mode = rng.randrange(3)
    if mode == 0:
        return replace_byte(packet, 3, packet[3] ^ rng.randint(1, 255))
    extra = rng.randbytes(rng.randint(1, 64))
    position = len(packet) if mode == 1 else rng.randrange(4, len(packet))
    return packet[:position] + extra + packet[position:]


def corrupt_checksum(packet, rng):
    return replace_byte(packet, len(packet) - 1, packet[-1] ^ rng.randint(1, 255))


def corrupt_and_rechecksum(packet, rng):
    mode = rng.randrange(4)
    offset = 4 + RECORD.size * rng.randrange(1, packet[3])
    if mode == 0:
        changed = replace_byte(packet, offset, 0)
    elif mode == 1:
        changed = replace_byte(packet, offset, packet[offset - RECORD.size])
    elif mode == 2:
        changed = replace_byte(packet, offset + 1, 0)
    else:
        changed = replace_byte(packet, offset + 2, packet[offset + 2] ^ rng.randint(1, 255))
    return with_checksum(changed[:-1])


def noise(_packet, rng):
    raw = rng.randbytes(rng.randint(0, 384))
    return HEADER + raw if rng.getrandbits(1) else raw


MUTATIONS = (
    ("truncated-prefix", truncate),
    ("interior-deletion", delete_interior),
    ("single-bit-flip", flip_bit),
    ("multi-byte-corruption", corrupt_bytes),
    ("wrong-length", alter_length),
    ("checksum-corruption", corrupt_checksum),
    ("corruption-with-new-checksum", corrupt_and_rechecksum),
    ("raw-noise", noise),
)


def corpus(per_group):
    rng = random.Random(SEED)
    seen = set()
    for name, mutate in MUTATIONS:
        count = 0
        for _ in range(FULL_CASES_PER_GROUP * 32):
            packet = valid_packet(rng)
            payload = mutate(packet, rng)
            if payload == packet or payload in seen:
                continue
            seen.add(payload)
            count += 1
            if count <= per_group:
                yield name, count, payload
            if count == FULL_CASES_PER_GROUP:
                break
        if count != FULL_CASES_PER_GROUP:
            raise ValueError(f"cannot generate {FULL_CASES_PER_GROUP} unique {name} cases")


def expected_value(data):
    if len(data) > 261:
        return -2
    if len(data) < 5 or not data.startswith(HEADER):
        return -1
    count = data[3]
    records = data[4:-1]
    if count > 64 or len(records) != count * RECORD.size:
        return -2
    if data[-1] != sum(data[:-1]) % 251:
        return -3
    total = 0
    previous_id = 0
    for item, quantity, price in RECORD.iter_unpack(records):
        if item <= previous_id:
            return -4
        if quantity == 0:
            return -5
        total += quantity * price
        previous_id = item
    return total


def check_packet(executable, payload, expected):
    try:
        result = subprocess.run(
            [executable], input=payload, capture_output=True, timeout=RUN_TIMEOUT, cwd=ROOT
        )
    except subprocess.TimeoutExpired as error:
        raise ValueError(f"no result within {RUN_TIMEOUT} seconds") from error

    check_result(result.returncode, result.stdout, result.stderr, expected)


def check_result(code, stdout, stderr, expected):
    if code != 0:
        crashed = (code & 0xC0000000) == 0xC0000000 if os.name == "nt" else code < 0
        status = "crash" if crashed else "unexpected exit"
        raise ValueError(f"{status} ({code}), stderr={stderr!r}")
    if stderr or not re.fullmatch(rb"-?\d+\r?\n", stdout):
        raise ValueError(f"unexpected output {stdout!r}, stderr={stderr!r}")
    actual = int(stdout)
    if actual != expected:
        raise ValueError(f"expected {expected}, got {actual}")


def check_split_packet(executable, chunks, expected):
    # Use files for output so a diagnostic cannot fill a pipe while input is staged.
    with TemporaryFile() as stdout, TemporaryFile() as stderr, subprocess.Popen(
        [executable], stdin=subprocess.PIPE, stdout=stdout, stderr=stderr, cwd=ROOT, bufsize=0,
    ) as process:
        early_exit = False
        try:
            for chunk in chunks:
                try:
                    process.stdin.write(chunk)
                    process.stdin.flush()
                except BrokenPipeError:
                    early_exit = True
                    break
                try:
                    process.wait(timeout=CHUNK_PAUSE_SECONDS)
                except subprocess.TimeoutExpired:
                    continue
                early_exit = True
                break
            process.stdin.close()
            code = process.wait(timeout=RUN_TIMEOUT)
        except subprocess.TimeoutExpired as error:
            raise ValueError(f"no result within {RUN_TIMEOUT} seconds after EOF") from error
        finally:
            if process.poll() is None:
                process.kill()
        stdout.seek(0)
        stderr.seek(0)
        check_result(code, stdout.read(2048), stderr.read(2048), expected)
        if early_exit:
            raise ValueError("process exited before EOF")


def check_fragmented_input(executable):
    chunks = (b"\x46", b"\x42\x01", b"\x01\x01\x02", b"\x02\x01", b"\x90")
    for label, count, expected in (
        ("complete", 5, 516), ("header EOF", 2, -1),
        ("record EOF", 3, -2), ("checksum EOF", 4, -2),
    ):
        try:
            check_split_packet(executable, chunks[:count], expected)
        except (OSError, ValueError) as error:
            raise ValueError(f"fragmented stdin {label}: {error}") from error


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fairyc", default="fairyc", help="Fairy C compiler path or command")
    parser.add_argument("--full", action="store_true", help="run all 1,024 damaged inputs")
    args = parser.parse_args()

    compiler = shutil.which(args.fairyc)
    if compiler is None:
        parser.error(f"cannot find Fairy C compiler {args.fairyc}")
    cases_per_group = FULL_CASES_PER_GROUP if args.full else QUICK_CASES_PER_GROUP
    cases = [
        (name, number, payload, expected_value(payload))
        for name, number, payload in corpus(cases_per_group)
    ]
    rejected = sum(expected < 0 for _, _, _, expected in cases)
    executable = ROOT / "build" / ("packet-ledger.exe" if os.name == "nt" else "packet-ledger")

    try:
        for profile, flags in (("development", []), ("release", ["--release"])):
            subprocess.run(
                [Path(compiler).resolve(), "build", "--locked", *flags],
                cwd=ROOT, check=True, timeout=BUILD_TIMEOUT,
            )
            check_fragmented_input(executable)
            print(f"{profile}: complete fragmented stdin and three early EOF cases passed")
            for name, number, payload, expected in cases:
                try:
                    check_packet(executable, payload, expected)
                except (OSError, ValueError) as error:
                    raise ValueError(
                        f"{profile} {name}/{number} (seed {SEED}): {error}; input={payload.hex()}"
                    ) from error
            print(
                f"{profile}: {len(cases)} inputs matched "
                f"({rejected} rejected, {len(cases) - rejected} accepted)"
            )
    except (OSError, subprocess.SubprocessError, ValueError) as error:
        parser.exit(1, f"packet ledger regression failed: {error}\n")


if __name__ == "__main__":
    main()
