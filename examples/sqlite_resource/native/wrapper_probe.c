/* Compile separately with the generated handles.h and sqlite_adapter.c. */
#include "handles.h"

int main(void) {
    void *db = NULL;
    void *stmt = NULL;
    int32_t value = 0;

    /* Failed open may still transfer a handle. */
    if (fairyc_wrap_demo_open(1, &db) == 0 || !db) return 1;
    if (fairyc_wrap_demo_close(&db) != 0 || db) return 2;

    if (fairyc_wrap_demo_open(0, &db) != 0 || !db) return 3;
    if (fairyc_wrap_demo_prepare(db, 3, &stmt) == 0 || stmt) return 4;
    if (fairyc_wrap_demo_prepare(db, 4, &stmt) != 0 || !stmt) return 5;
    /* The adapter rejects a premature close. The caller keeps the handle. */
    void *original = db;
    if (fairyc_wrap_demo_close(&db) == 0 || db != original) return 6;
    if (fairyc_wrap_demo_step(stmt, &value) == 0) return 7;
    /* Finalize releases the statement while repeating the step error. */
    if (fairyc_wrap_demo_finalize(&stmt) == 0 || stmt) return 8;
    if (fairyc_wrap_demo_close(&db) != 0 || db) return 9;
    return 0;
}
