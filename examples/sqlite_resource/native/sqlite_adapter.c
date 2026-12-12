#include "sqlite_adapter.h"
#include <stdio.h>
#include <string.h>
#include <sqlite3.h>

/* Single-threaded test instrumentation. These pointers observe live handles.
   Only the Fairy owners decide when to call finalize and close. */
static sqlite3 *live_db;
static sqlite3_stmt *live_stmt;
static char events[16];
static size_t used;
static int failed;
static int step_error;

static void record(char event) {
    if (used + 1 >= sizeof events) {
        failed = 1;
        return;
    }
    events[used++] = event;
    events[used] = '\0';
}

int32_t demo_open(int32_t scenario, void **output) {
    *output = NULL;
    if (scenario == 2) return SQLITE_NOMEM; /* Inject a failure before acquisition. */
    sqlite3 *db = NULL;
    const char *uri = scenario == 1 ? "file::memory:?mode=invalid" : ":memory:";
    int rc = sqlite3_open_v2(uri, &db,
        SQLITE_OPEN_READWRITE | SQLITE_OPEN_CREATE | SQLITE_OPEN_URI, NULL);
    if (db != NULL) {
        record('O');
        live_db = db;
        *output = db;
    }
    return rc;
}

int32_t demo_close(void *handle) {
    if (handle == NULL || handle != live_db || live_stmt != NULL) {
        failed = 1;
        return SQLITE_MISUSE;
    }
    record('C');
    int rc = sqlite3_close(live_db);
    if (rc != SQLITE_OK) failed = 1;
    else live_db = NULL;
    return rc;
}

int32_t demo_prepare(void *handle, int32_t scenario, void **output) {
    *output = NULL;
    if (handle == NULL || handle != live_db || live_stmt != NULL) {
        failed = 1;
        return SQLITE_MISUSE;
    }
    const char *sql = "SELECT 6 * 7";
    if (scenario == 3) sql = "SELECT FROM";
    if (scenario == 4) sql = "SELECT abs(-9223372036854775808)";
    sqlite3_stmt *stmt = NULL;
    int rc = sqlite3_prepare_v2(live_db, sql, -1, &stmt, NULL);
    if (stmt != NULL) {
        record('P');
        live_stmt = stmt;
        *output = stmt;
    }
    return rc;
}

int32_t demo_step(void *handle, int32_t *output) {
    if (handle == NULL || handle != live_stmt) {
        failed = 1;
        return SQLITE_MISUSE;
    }
    record('S');
    int rc = sqlite3_step(live_stmt);
    if (rc != SQLITE_ROW) {
        step_error = rc;
        return rc;
    }
    *output = sqlite3_column_int(live_stmt, 0);
    return SQLITE_OK;
}

int32_t demo_finalize(void *handle) {
    if (handle == NULL || handle != live_stmt) {
        failed = 1;
        return SQLITE_MISUSE;
    }
    record('F');
    int rc = sqlite3_finalize(live_stmt);
    live_stmt = NULL;
    /* finalize destroys the statement even if it repeats the last step error. */
    if (rc != step_error) failed = 1;
    return rc;
}

int32_t demo_closed(void) {
    record('X');
    return live_db == NULL && live_stmt == NULL;
}

int32_t demo_report(int32_t scenario, int32_t outcome) {
    static const char *const labels[] = {
        "success", "open-error", "no-handle", "prepare-error",
        "step-error", "early-return", "explicit-close"
    };
    static const char *const expected[] = {
        "OPSFC", "OC", "", "OC", "OPSFC", "OPFC", "OPSFCX"
    };
    static const int32_t results[] = {42, -10, -10, -20, -30, -40, 42};
    if (scenario < 0 || scenario >= 7) return 1;
    if (outcome != results[scenario] || strcmp(events, expected[scenario]) != 0 ||
        live_db != NULL || live_stmt != NULL) failed = 1;
    if (printf("%s result=%d events=%s %s\n", labels[scenario], (int)outcome,
               used ? events : "-", failed ? "FAIL" : "ok") < 0) failed = 1;
    events[0] = '\0';
    used = 0;
    step_error = 0;
    return failed;
}
