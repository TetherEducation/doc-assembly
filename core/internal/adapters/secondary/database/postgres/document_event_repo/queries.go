package documenteventrepo

const (
	queryCreate = `
		INSERT INTO execution.document_events (
			document_id, event_type, actor_type, actor_id,
			old_status, new_status, recipient_id, metadata, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	// Bound a late observation by the signer's first known action before
	// pagination. Keep the original observation in the audit log. This also
	// works when the action arrives later, or its time is refined on retry.
	queryFindByDocumentID = `
		WITH events AS (
			SELECT *,
				min(created_at) FILTER (WHERE event_type IN (
					'RECIPIENT_DELIVERED', 'RECIPIENT_SIGNED', 'RECIPIENT_DECLINED'
				)) OVER (
					PARTITION BY recipient_id, metadata->>'attemptId', metadata->>'recipientEmail'
				) AS first_action
			FROM execution.document_events
			WHERE document_id = $1
		), timeline AS (
			SELECT *, event_type = 'RECIPIENT_SENT'
				AND metadata->>'timeSource' = 'engine'
				AND metadata->>'attemptId' IS NOT NULL
				AND created_at > first_action AS bounded
			FROM events
		)
		SELECT id, document_id, event_type, actor_type, actor_id,
		       old_status, new_status, recipient_id,
		       CASE WHEN bounded THEN metadata || '{"timeSource":"bounded"}'::jsonb
		            ELSE metadata END AS metadata,
		       CASE WHEN bounded THEN first_action ELSE created_at END AS created_at
		FROM timeline
		ORDER BY created_at DESC, CASE event_type
			WHEN 'DOCUMENT_COMPLETED' THEN 5
			WHEN 'DOCUMENT_DECLINED' THEN 5
			WHEN 'RECIPIENT_SIGNED' THEN 4
			WHEN 'RECIPIENT_DECLINED' THEN 4
			WHEN 'RECIPIENT_DELIVERED' THEN 3
			WHEN 'RECIPIENT_SENT' THEN 2
			WHEN 'DOCUMENT_SENT' THEN 1
			ELSE 0 END DESC, id DESC
		LIMIT $2 OFFSET $3
	`
)

const (
	// queryLockDocumentEvents serializes CreateOnce calls for one document until
	// the transaction ends, so two writers cannot both see "no such event".
	queryLockDocumentEvents = `SELECT pg_advisory_xact_lock(hashtext('document_events:' || $1::text))`

	// Ignore acknowledgements from superseded attempts, including retries
	// that would otherwise refine the time on an existing send.
	queryActiveSendAttempt = `
		SELECT EXISTS (
			SELECT 1 FROM execution.documents
			WHERE id = $1::uuid AND active_attempt_id::text = $2::jsonb->>'attemptId'
		)
	`

	// queryCreateOnce inserts the event unless one with the same document,
	// type, recipient, attemptId and recipientEmail exists. The email keeps two
	// signers apart when an attempt recipient has no document recipient.
	queryCreateOnce = `
		INSERT INTO execution.document_events (
			document_id, event_type, actor_type, actor_id,
			old_status, new_status, recipient_id, metadata, created_at
		)
		SELECT $1::uuid, $2::varchar, $3::varchar, $4::varchar, $5::varchar, $6::varchar, $7::uuid, $8::jsonb, $9::timestamptz
		WHERE NOT EXISTS (
			SELECT 1 FROM execution.document_events
			WHERE document_id = $1::uuid
			  AND event_type = $2::varchar
			  AND recipient_id IS NOT DISTINCT FROM $7::uuid
			  AND metadata->>'attemptId' IS NOT DISTINCT FROM $8::jsonb->>'attemptId'
			  AND metadata->>'recipientEmail' IS NOT DISTINCT FROM $8::jsonb->>'recipientEmail'
		)
	`

	// queryUpgradeRecipientTime replaces an observed recipient event time with the
	// provider's, on the same event.
	queryUpgradeRecipientTime = `
		UPDATE execution.document_events
		SET created_at = $5::timestamptz, metadata = $4::jsonb, actor_type = $6::varchar
		WHERE document_id = $1::uuid
		  AND event_type = $2::varchar
		  AND recipient_id IS NOT DISTINCT FROM $3::uuid
		  AND metadata->>'attemptId' IS NOT DISTINCT FROM $4::jsonb->>'attemptId'
		  AND metadata->>'recipientEmail' IS NOT DISTINCT FROM $4::jsonb->>'recipientEmail'
		  AND COALESCE(metadata->>'timeSource', '') <> 'provider'
	`
)
