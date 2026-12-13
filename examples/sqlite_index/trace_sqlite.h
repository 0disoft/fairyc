/* Included only in the demo's temporary copy of sqlite_adapter.c. */
#include <sqlite3.h>
#include <stdio.h>
#include <stdlib.h>

static sqlite3 *connection;
static sqlite3_stmt *live[8];
static size_t prepared;

static int trace_open(const char *name, sqlite3 **out) {
    if (connection) abort();
    int rc = sqlite3_open(name, out);
    connection = *out;
    if (connection) fprintf(stderr, "trace open\n");
    return rc;
}

static int trace_prepare(sqlite3 *db, const char *sql, int n, sqlite3_stmt **out,
                         const char **tail) {
    if (!connection || db != connection) abort();
    int rc = sqlite3_prepare_v2(db, sql, n, out, tail);
    if (*out) {
        if (prepared == sizeof live / sizeof live[0]) abort();
        live[prepared++] = *out;
        fprintf(stderr, "trace prepare-%zu\n", prepared);
    }
    return rc;
}

static int trace_finalize(sqlite3_stmt *stmt) {
    if (!stmt) return sqlite3_finalize(NULL);
    for (size_t i = 0; i < prepared; ++i) {
        if (live[i] == stmt) {
            live[i] = NULL;
            int rc = sqlite3_finalize(stmt);
            fprintf(stderr, "trace finalize-%zu\n", i + 1);
            return rc;
        }
    }
    abort();
}

static int trace_close(sqlite3 *db) {
    if (!connection || db != connection || sqlite3_next_stmt(db, NULL)) abort();
    for (size_t i = 0; i < prepared; ++i) {
        if (live[i]) abort();
    }
    int rc = sqlite3_close(db);
    if (rc == SQLITE_OK) {
        connection = NULL;
        fprintf(stderr, "trace close\n");
    }
    return rc;
}

#define sqlite3_open trace_open
#define sqlite3_prepare_v2 trace_prepare
#define sqlite3_finalize trace_finalize
#define sqlite3_close trace_close
