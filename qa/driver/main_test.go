package main

import (
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestDriverRegistersEveryRule(t *testing.T) {
	as := analyzers()
	if err := analysis.Validate(as); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"project_agent_branch": true, "project_class_without_detail": true, "project_coordinator_absence": true,
		"project_fakeclock_count": true, "project_floor_by_time": true, "project_foreign_strict_parse": true,
		"project_hostname_read": true, "project_identity_fold": true, "project_inbox_socket_dir": true,
		"project_keeper_log_barrier": true, "project_ledger_built_by_hand": true, "project_lifecycle_turn": true,
		"project_memory_ahead_of_store": true, "project_messages_loop": true, "project_multipart_send_unchecked": true,
		"project_pending_loss_unsettled": true, "project_problem_error_text": true, "project_question_unresolved": true,
		"project_questions_item_by_room": true, "project_refusal_reason_text": true, "project_room_default": true,
		"project_seat_hold_unrecorded": true, "project_store_refusal_lost": true, "project_test_conn_read": true,
		"project_transport_home": true, "project_trust_class_unproven": true,
		// The kit's two rules on what an exit answer stands for (the kit's qa module).
		"project_exit_answer": true, "project_exit_folded_to_absence": true,
	}
	for _, a := range as {
		delete(want, a.Name)
	}
	if len(want) != 0 {
		t.Fatalf("rules not registered: %v", want)
	}
}
