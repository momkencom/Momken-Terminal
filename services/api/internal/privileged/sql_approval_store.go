package privileged

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
)

// SQLApprovalVerifier consumes an owner-approved MCP approval only when every
// identity and operation field matches the signed privileged request. The MCP
// token ID is the actor ID; legacy MCP approvals have NULL privileged fields
// and can never satisfy this verifier.
type SQLApprovalVerifier struct{ DB *sql.DB }

func (v SQLApprovalVerifier) Consume(approvalID string, binding ApprovalBinding) error {
	if v.DB == nil || approvalID == "" || binding.UserID == "" || binding.DeviceID == "" || binding.ActorID == "" || binding.Operation == "" || binding.PolicyVersion <= 0 {
		return ErrApprovalInvalid
	}
	digest, err := hex.DecodeString(binding.ArgumentsSHA256)
	if err != nil || len(digest) != 32 {
		return ErrApprovalInvalid
	}
	result, err := v.DB.ExecContext(context.Background(), `UPDATE mcp_approvals
		SET status='consumed', consumed_at=now()
		WHERE id=$1 AND user_id=$2 AND host_id=$3 AND token_id=$4
		  AND tool=$5 AND privileged_operation=$5
		  AND privileged_arguments_sha256=$6 AND privileged_policy_version=$7
		  AND status='approved' AND expires_at>now() AND consumed_at IS NULL`,
		approvalID, binding.UserID, binding.DeviceID, binding.ActorID,
		binding.Operation, digest, binding.PolicyVersion)
	if err != nil {
		return errors.Join(ErrApprovalInvalid, fmt.Errorf("consume privileged approval: %w", err))
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		if err != nil {
			return errors.Join(ErrApprovalInvalid, fmt.Errorf("read privileged approval result: %w", err))
		}
		return ErrApprovalInvalid
	}
	return nil
}
