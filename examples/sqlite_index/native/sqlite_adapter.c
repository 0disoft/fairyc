#define _POSIX_C_SOURCE 200809L
#include "sqlite_adapter.h"
#include <sqlite3.h>
#include <zlib.h>
#include <limits.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

typedef struct {
    sqlite3_stmt *seen, *lookup, *put, *stamp;
    char fingerprint[192];
} Writer;

int32_t index_open(void **output) {
    sqlite3 *db = NULL;
    int rc = sqlite3_open("index.sqlite3", &db);
    *output = db;
    if (rc != SQLITE_OK) return rc;
    return sqlite3_exec(db,
        "BEGIN IMMEDIATE;"
        "CREATE TABLE IF NOT EXISTS file_index("
        "path TEXT PRIMARY KEY, lines INTEGER NOT NULL, matches INTEGER NOT NULL);"
        "CREATE TABLE IF NOT EXISTS file_stamp(path TEXT PRIMARY KEY, stamp TEXT NOT NULL);"
        "CREATE TEMP TABLE visited(path TEXT PRIMARY KEY);", NULL, NULL, NULL);
}

int32_t index_close(void *handle) {
    // Closing with a pending transaction rolls back an incomplete scan.
    return sqlite3_close(handle);
}

int32_t index_finalize(void *statement) {
    Writer *w = statement;
    int rc = SQLITE_OK;
    if (!w) return rc;
    sqlite3_stmt *all[] = {w->seen, w->lookup, w->put, w->stamp};
    for (size_t i = 0; i < sizeof(all)/sizeof(all[0]); ++i) {
        int result = sqlite3_finalize(all[i]);
        if (rc == SQLITE_OK) rc = result;
    }
    free(w);
    return rc;
}

int32_t index_prepare(void *database, void **output) {
    *output = NULL;
    Writer *w = calloc(1, sizeof(*w));
    if (!w) return SQLITE_NOMEM;
    int rc = sqlite3_prepare_v2(database, "INSERT INTO visited VALUES(?)", -1, &w->seen, NULL);
    if (rc == SQLITE_OK) rc = sqlite3_prepare_v2(database,
        "SELECT 1 FROM file_stamp JOIN file_index USING(path) WHERE path=? AND stamp=?",
        -1, &w->lookup, NULL);
    if (rc == SQLITE_OK) rc = sqlite3_prepare_v2(database,
        "INSERT OR REPLACE INTO file_index(path,lines,matches) VALUES(?,?,?)", -1, &w->put, NULL);
    if (rc == SQLITE_OK) rc = sqlite3_prepare_v2(database,
        "INSERT OR REPLACE INTO file_stamp(path,stamp) VALUES(?,?)", -1, &w->stamp, NULL);
    if (rc != SQLITE_OK) { index_finalize(w); return rc; }
    *output = w;
    return SQLITE_OK;
}

static int fingerprint(const uint8_t *path, size_t length, char *out, size_t capacity) {
    if (length > INT_MAX) return 0;
    char *name = strndup((const char *)path, length);
    if (!name) return 0;
    struct stat st;
    int valid = lstat(name, &st) == 0 && S_ISREG(st.st_mode);
    free(name);
    if (!valid) return 0;
    int n = snprintf(out, capacity, "%ju:%ju:%jd:%jd:%ld:%jd:%ld",
        (uintmax_t)st.st_dev, (uintmax_t)st.st_ino, (intmax_t)st.st_size,
        (intmax_t)st.st_mtim.tv_sec, st.st_mtim.tv_nsec,
        (intmax_t)st.st_ctim.tv_sec, st.st_ctim.tv_nsec);
    return n > 0 && (size_t)n < capacity;
}

static int bind_path(sqlite3_stmt *stmt, const uint8_t *path, size_t length) {
    return sqlite3_bind_text(stmt, 1, (const char *)path, (int)length, SQLITE_TRANSIENT) == SQLITE_OK;
}

static int execute(sqlite3_stmt *stmt) {
    return sqlite3_step(stmt) == SQLITE_DONE && sqlite3_reset(stmt) == SQLITE_OK;
}

// One visit precedes each put. A hit skips reading the file entirely.
int32_t index_visit(void *statement, const uint8_t *path, size_t length) {
    Writer *w = statement;
    if (!fingerprint(path, length, w->fingerprint, sizeof(w->fingerprint)) ||
        !bind_path(w->seen, path, length) || !execute(w->seen) ||
        !bind_path(w->lookup, path, length) ||
        sqlite3_bind_text(w->lookup, 2, w->fingerprint, -1, SQLITE_TRANSIENT) != SQLITE_OK) return -1;
    int rc = sqlite3_step(w->lookup);
    if (sqlite3_reset(w->lookup) != SQLITE_OK) return -1;
    return rc == SQLITE_ROW ? 1 : rc == SQLITE_DONE ? 0 : -1;
}

int32_t index_put(void *statement, const uint8_t *path, size_t length, size_t lines, size_t matches) {
    Writer *w = statement;
    char stamp[sizeof(w->fingerprint)];
    if (!fingerprint(path, length, stamp, sizeof(stamp)) || strcmp(stamp, w->fingerprint)) return SQLITE_BUSY;
    if (lines > INT64_MAX || matches > INT64_MAX) return SQLITE_TOOBIG;
    if (!bind_path(w->put, path, length) ||
        sqlite3_bind_int64(w->put, 2, (sqlite3_int64)lines) != SQLITE_OK ||
        sqlite3_bind_int64(w->put, 3, (sqlite3_int64)matches) != SQLITE_OK || !execute(w->put) ||
        !bind_path(w->stamp, path, length) ||
        sqlite3_bind_text(w->stamp, 2, stamp, -1, SQLITE_TRANSIENT) != SQLITE_OK ||
        !execute(w->stamp)) return SQLITE_ERROR;
    return SQLITE_OK;
}

int64_t index_total(void *database, int32_t matches) {
    sqlite3_stmt *stmt = NULL;
    const char *sql = matches ?
        "SELECT coalesce(sum(matches),0) FROM file_index JOIN visited USING(path)" :
        "SELECT coalesce(sum(lines),0) FROM file_index JOIN visited USING(path)";
    if (sqlite3_prepare_v2(database, sql, -1, &stmt, NULL) != SQLITE_OK) return -1;
    int64_t value = sqlite3_step(stmt) == SQLITE_ROW ? sqlite3_column_int64(stmt, 0) : -1;
    return sqlite3_finalize(stmt) == SQLITE_OK ? value : -1;
}

int32_t index_commit(void *database) {
    return sqlite3_exec(database,
        "DELETE FROM file_index WHERE path NOT IN (SELECT path FROM visited);"
        "DELETE FROM file_stamp WHERE path NOT IN (SELECT path FROM visited);"
        "COMMIT", NULL, NULL, NULL);
}

int32_t index_query(const uint8_t *query, size_t length, int32_t compressed) {
    if (length > INT_MAX) return SQLITE_TOOBIG;
    sqlite3 *db = NULL;
    sqlite3_stmt *stmt = NULL;
    gzFile zip = NULL;
    int rc = sqlite3_open_v2("index.sqlite3", &db, SQLITE_OPEN_READONLY, NULL);
    if (rc == SQLITE_OK) rc = sqlite3_prepare_v2(db,
        "SELECT json_object('path',path,'lines',lines,'matches',matches) || char(10) "
        "FROM file_index WHERE instr(path,?) > 0 ORDER BY path", -1, &stmt, NULL);
    if (rc == SQLITE_OK) rc = sqlite3_bind_text(stmt, 1, length ? (const char *)query : "",
                                               (int)length, SQLITE_TRANSIENT);
    if (rc == SQLITE_OK && compressed) {
        int fd = dup(STDOUT_FILENO);
        if (fd >= 0) zip = gzdopen(fd, "wb");
        if (!zip) { if (fd >= 0) close(fd); rc = SQLITE_IOERR; }
    }
    while (rc == SQLITE_OK) {
        int step = sqlite3_step(stmt);
        if (step == SQLITE_DONE) break;
        if (step != SQLITE_ROW) { rc = step; break; }
        const unsigned char *row = sqlite3_column_text(stmt, 0);
        int n = sqlite3_column_bytes(stmt, 0);
        if (!row || (zip ? gzwrite(zip, row, (unsigned)n) != n :
                     fwrite(row, 1, (size_t)n, stdout) != (size_t)n)) rc = SQLITE_IOERR;
    }
    if (zip && gzclose(zip) != Z_OK) rc = SQLITE_IOERR;
    if (!compressed && fflush(stdout)) rc = SQLITE_IOERR;
    if (sqlite3_finalize(stmt) != SQLITE_OK) rc = SQLITE_ERROR;
    if (sqlite3_close(db) != SQLITE_OK) rc = SQLITE_ERROR;
    return rc;
}
