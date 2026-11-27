package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"
)

type registrationNativeLockCancelOutcome20261108 struct {
	Result registrationUserCommandResult
	Err    error
}

// SOURCE-only until a reviewed native controller enables the shared fixture.
// This is a real server row-lock wait plus driver cancellation, not a mock
// isolation assertion, concurrent uniqueness proof, or SQL Server oracle.
func TestRegistrationNativeFirstUserLockCancellation20261108(t *testing.T) {
	f := registrationNativeFirstFixture20261108New(t, "lock-cancel")
	setup, setupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer setupCancel()
	registrationNativeFirstWrite20261108(t, f, "seed-intent", map[string]any{"database": f.name, "userid": 1})
	if _, err := f.observer.ExecContext(setup, "INSERT INTO `user` (userid,username,nickname,password) VALUES (1,'native-lock-fixture','lock-fixture','fixture-only')"); err != nil {
		t.Fatal(err)
	}
	before := registrationNativeFirstSnapshot20261108Read(t, f.observer)
	registrationNativeFirstWrite20261108(t, f, "seeded-before", before)
	if len(before.Rows) != 1 || before.Allocator != 1077 || len(before.Rows[0]) != 71 || string(before.Rows[0][0].Bytes) != "1" {
		t.Fatal("owned one-row lock fixture did not preserve the original allocator")
	}

	lockerDB := registrationNativeFirstOpen20261108(t, f.config)
	t.Cleanup(func() {
		if err := lockerDB.Close(); err != nil {
			t.Errorf("native owned locker pool close: %v", err)
		}
	})
	lockerCtx, lockerCancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer lockerCancel()
	locker, err := lockerDB.Conn(lockerCtx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := locker.Close(); err != nil {
			t.Errorf("native held locker close: %v", err)
		}
	}()
	_, lockerID := registrationNativeFirstClock20261108(t, f, locker, "locker-before")
	lockTx, err := locker.BeginTx(lockerCtx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lockTx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			t.Errorf("native owned locker rollback: %v", err)
		}
	}()
	var lockedID int64
	if err := lockTx.QueryRowContext(lockerCtx, "SELECT userid FROM `user` WHERE userid=1 FOR UPDATE").Scan(&lockedID); err != nil || lockedID != 1 {
		t.Fatal("owned fixture row lock was not acquired")
	}
	registrationNativeFirstWrite20261108(t, f, "locker-held", map[string]any{"connection_id": lockerID, "userid": lockedID})

	actorConfig := f.config.Clone()
	// Keep the bounded server-wait observation inside the actor's read deadline;
	// otherwise a 3s I/O timeout could beat the deliberate context cancellation.
	actorConfig.ReadTimeout = 10 * time.Second
	registrationNativeFirstWrite20261108(t, f, "actor-driver-profile", map[string]any{"read_timeout_ns": actorConfig.ReadTimeout.Nanoseconds(), "write_timeout_ns": actorConfig.WriteTimeout.Nanoseconds()})
	f.actor = registrationNativeFirstOpen20261108(t, actorConfig)
	commandCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	actor, err := f.actor.Conn(commandCtx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := actor.Close(); err != nil {
			t.Errorf("native held actor close: %v", err)
		}
	}()
	_, actorID := registrationNativeFirstClock20261108(t, f, actor, "actor-before")
	_, observerID := registrationNativeFirstClock20261108(t, f, f.observer, "observer-before")
	if actorID == observerID || actorID == lockerID || observerID == lockerID {
		t.Fatal("native actor/locker/observer require separate server connections")
	}
	plan := registrationNativeFirstPlan20261108(t)
	result := make(chan registrationNativeLockCancelOutcome20261108, 1)
	var worker sync.WaitGroup
	worker.Add(1)
	go func() {
		defer worker.Done()
		out, err := executeRegistrationUserCommand(commandCtx, actor, plan)
		result <- registrationNativeLockCancelOutcome20261108{out, err}
	}()
	resultConsumed := false
	defer func() {
		cancel()
		// Join is evidence only after it returns. A reviewed runner must also
		// bound the test process; the later result timer is not a hard join bound.
		worker.Wait()
		if !resultConsumed {
			late := <-result
			registrationNativeFirstWrite20261108(t, f, "failed-path-command", map[string]any{"result": late.Result, "error": fmt.Sprint(late.Err), "worker_joined": true})
		}
	}()

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer waitCancel()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	observed := false
	for !observed {
		select {
		case early := <-result:
			resultConsumed = true
			worker.Wait()
			registrationNativeFirstWrite20261108(t, f, "early-command", map[string]any{"result": early.Result, "error": fmt.Sprint(early.Err), "worker_joined": true})
			t.Fatal("native command ended before the owned row-lock wait was observed")
		case <-waitCtx.Done():
			t.Fatal("native owned row-lock wait was not observed within the bound")
		case <-ticker.C:
			var state, isolation string
			var query sql.NullString
			err := f.observer.QueryRowContext(waitCtx, "SELECT trx_state,trx_isolation_level,trx_query FROM information_schema.INNODB_TRX WHERE trx_mysql_thread_id=?", actorID).
				Scan(&state, &isolation, &query)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			if state != "LOCK WAIT" {
				continue
			}
			if isolation != "SERIALIZABLE" || !query.Valid || query.String != registrationUsernameLockQuery {
				t.Fatal("the active server transaction is not the expected SERIALIZABLE registration scan")
			}
			var requestingID, blockingID int64
			if err := f.observer.QueryRowContext(waitCtx, "SELECT req.PROCESSLIST_ID,blk.PROCESSLIST_ID FROM performance_schema.data_lock_waits w JOIN performance_schema.threads req ON req.THREAD_ID=w.REQUESTING_THREAD_ID JOIN performance_schema.threads blk ON blk.THREAD_ID=w.BLOCKING_THREAD_ID WHERE req.PROCESSLIST_ID=?", actorID).
				Scan(&requestingID, &blockingID); err != nil || requestingID != actorID || blockingID != lockerID {
				t.Fatal("registration wait was not attributed to the exact owned locker connection")
			}
			registrationNativeFirstWrite20261108(t, f, "active-lock-wait", map[string]any{"actor_connection_id": actorID, "locker_connection_id": lockerID, "trx_state": state, "trx_isolation_level": isolation, "trx_query": query.String})
			observed = true
		}
	}

	canceledAt := time.Now()
	cancel()
	var finished registrationNativeLockCancelOutcome20261108
	select {
	case finished = <-result:
		resultConsumed = true
	case <-time.After(10 * time.Second):
		t.Fatal("native canceled command did not return within the driver I/O bound")
	}
	worker.Wait()
	registrationNativeFirstWrite20261108(t, f, "canceled-command", map[string]any{"result": finished.Result, "error": fmt.Sprint(finished.Err), "elapsed_ns": time.Since(canceledAt).Nanoseconds(), "worker_joined": true})
	if !errors.Is(finished.Err, context.Canceled) || finished.Result.Identity != 0 || finished.Result.Commit != registrationUserCommitNotAttempted {
		t.Fatal("native lock cancellation was not a pre-INSERT, pre-COMMIT failure")
	}
	if err := lockTx.Rollback(); err != nil {
		t.Fatal("owned locker rollback was not confirmed")
	}
	registrationNativeFirstWrite20261108(t, f, "locker-released", map[string]any{"connection_id": lockerID, "rollback_confirmed": true})
	after := registrationNativeFirstSnapshot20261108Read(t, f.observer)
	registrationNativeFirstWrite20261108(t, f, "after-cancel", after)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("canceled registration changed the complete row/DDL/allocator baseline")
	}
	f.final, f.qualified = after, true
}
