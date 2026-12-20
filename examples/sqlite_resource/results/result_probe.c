#include "sqlite_adapter.h"
#include "handles.h"

/* Compare the same event sequences as the handwritten Fairy C owners. */
static int run_case(int32_t scenario) {
    fairyc_result_demo_open db = fairyc_acquire_demo_open(scenario);
    int32_t outcome = -10;
    if (db.status == 0 && db.owner.handle) {
        fairyc_result_demo_prepare stmt = fairyc_acquire_demo_prepare(db.owner.handle, scenario);
        outcome = -20;
        if (stmt.status == 0 && stmt.owner.handle) {
            if (scenario == 5) {
                outcome = -40;
            } else if (demo_step(stmt.owner.handle, &outcome) != 0) {
                outcome = -30;
            }
            fairyc_result_demo_prepare end = fairyc_release_demo_prepare(&stmt.owner);
            if (stmt.owner.handle || end.owner.handle || (end.status != 0) != (scenario == 4)) return 1;
        } else if (stmt.owner.handle) {
            return 2;
        }
    }
    if (db.owner.handle) {
        fairyc_result_demo_open end = fairyc_release_demo_open(&db.owner);
        if (db.owner.handle || end.owner.handle || end.status != 0) return 3;
    }
    if (scenario == 6 && !demo_closed()) return 4;
    return demo_report(scenario, outcome);
}

int32_t check_results(void) {
    for (int32_t i = 0; i < 7; ++i) {
        if (run_case(i)) return 10 + i;
    }
    /* Inject a premature close after the ordinary event checks. The adapter
       rejects it while the statement lives. Only the returned owner is live. */
    fairyc_result_demo_open db = fairyc_acquire_demo_open(0);
    if (db.status || !db.owner.handle) return 20;
    void *original = db.owner.handle;
    fairyc_result_demo_prepare stmt = fairyc_acquire_demo_prepare(original, 0);
    if (stmt.status || !stmt.owner.handle) return 21;
    fairyc_result_demo_open retained = fairyc_release_demo_open(&db.owner);
    if (!retained.status || db.owner.handle || retained.owner.handle != original) return 22;
    fairyc_result_demo_prepare end = fairyc_release_demo_prepare(&stmt.owner);
    if (end.status || end.owner.handle || stmt.owner.handle) return 23;
    fairyc_result_demo_open closed = fairyc_release_demo_open(&retained.owner);
    if (closed.status || closed.owner.handle || retained.owner.handle || !demo_closed()) return 24;
    return 0;
}
