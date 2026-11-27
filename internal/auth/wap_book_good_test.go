package auth

import "testing"

func TestWAPBookGoodConstructor(t *testing.T)          { rewardConstructorTest(t, true) }
func TestWAPBookGoodCompleteSQL(t *testing.T)          { rewardCompleteSQLTest(t, true) }
func TestWAPBookGoodReturningTipCFG(t *testing.T)      { rewardReturningTipTest(t, true) }
func TestWAPBookGoodDuplicateAndStatus(t *testing.T)   { rewardDuplicateAndStatusTest(t, true) }
func TestWAPBookGoodCallbackPrefixes(t *testing.T)     { rewardCallbackPrefixTest(t, true) }
func TestWAPBookGoodPendingNullReceiver(t *testing.T)  { rewardPendingNullAndReceiverTest(t, true) }
func TestWAPBookGoodLifecyclePreparation(t *testing.T) { rewardLifecyclePreparationTest(t, true) }
