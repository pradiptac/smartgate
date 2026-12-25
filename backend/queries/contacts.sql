-- name: SupersedeContactChallenges :exec
UPDATE contact_challenges SET superseded_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND contact_type = @contact_type AND contact_hmac = @contact_hmac
  AND verified_at IS NULL AND superseded_at IS NULL;

-- name: InsertContactChallenge :exec
INSERT INTO contact_challenges (id, tenant_id, contact_type, contact_hmac, code_hmac, max_attempts, expires_at, ip_address)
VALUES (@id, @tenant_id, @contact_type, @contact_hmac, @code_hmac, @max_attempts, @expires_at, @ip_address);

-- name: AttemptContactChallenge :one
-- Counts the attempt before the code is compared, so parallel guesses cannot exceed the limit.
UPDATE contact_challenges SET attempts = attempts + 1
WHERE tenant_id = @tenant_id AND id = @id AND verified_at IS NULL AND superseded_at IS NULL
  AND expires_at > @now::timestamptz AND attempts < max_attempts
RETURNING code_hmac, contact_type;

-- name: VerifyContactChallenge :exec
UPDATE contact_challenges
SET verified_at = @now::timestamptz, verification_token_hash = @token_hash::bytea, verification_expires_at = @token_expires_at::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: FindContactVerification :one
SELECT id FROM contact_challenges
WHERE tenant_id = @tenant_id AND verification_token_hash = @token_hash::bytea
  AND verification_used_at IS NULL AND verification_expires_at > @now::timestamptz;

-- name: UseContactVerification :execrows
UPDATE contact_challenges SET verification_used_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND verification_token_hash = @token_hash::bytea
  AND contact_type = @contact_type AND contact_hmac = @contact_hmac
  AND verification_used_at IS NULL AND verification_expires_at > @now::timestamptz;
