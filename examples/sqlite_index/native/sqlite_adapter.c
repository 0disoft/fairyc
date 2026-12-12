#include "sqlite_adapter.h"
#include <sqlite3.h>
#include <limits.h>

int32_t index_open(void **output) {
    sqlite3 *db = NULL;
    int rc = sqlite3_open("index.sqlite3", &db);
    *output = db;
    if (rc != SQLITE_OK) return rc;
    return sqlite3_exec(db,
        "BEGIN IMMEDIATE;"
        "CREATE TABLE IF NOT EXISTS file_index("
        "path TEXT PRIMARY KEY, lines INTEGER NOT NULL, matches INTEGER NOT NULL);"
        "DELETE FROM file_index;", NULL, NULL, NULL);
}

int32_t index_close(void *handle) {
    // Closing with a pending transaction rolls back an incomplete scan.
    return sqlite3_close(handle);
}

int32_t index_prepare(void *database, void **output) {
    sqlite3_stmt *stmt = NULL;
    int rc = sqlite3_prepare_v2(database,
        "INSERT INTO file_index(path,lines,matches) VALUES(?,?,?)", -1, &stmt, NULL);
    *output = stmt;
    return rc;
}

int32_t index_put(void *statement, const uint8_t *path, size_t length, size_t lines, size_t matches) {
    sqlite3_stmt *stmt = statement;
    if (length > INT_MAX || lines > INT64_MAX || matches > INT64_MAX) return SQLITE_TOOBIG;
    int rc = sqlite3_reset(stmt);
    if (rc == SQLITE_OK) rc = sqlite3_bind_text(stmt, 1, (const char *)path, (int)length, SQLITE_TRANSIENT);
    if (rc == SQLITE_OK) rc = sqlite3_bind_int64(stmt, 2, (sqlite3_int64)lines);
    if (rc == SQLITE_OK) rc = sqlite3_bind_int64(stmt, 3, (sqlite3_int64)matches);
    if (rc != SQLITE_OK) return rc;
    rc = sqlite3_step(stmt);
    return rc == SQLITE_DONE ? SQLITE_OK : rc;
}

int32_t index_finalize(void *statement) {
    return sqlite3_finalize(statement);
}

int32_t index_commit(void *database) {
    return sqlite3_exec(database, "COMMIT", NULL, NULL, NULL);
}
