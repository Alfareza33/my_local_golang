package main

import (
	"encoding/json" // ✅ import json
	"fmt"
)

// Definisi payload dummy SQS
type SQSPayload_Chunking struct {
	JobID int    `json:"schedule_id"`
	S3Key string `json:"s3_key"`
}

// Fungsi kirim dummy SQS
func SendToChunkingSQS(jobID int, s3Key string) SQSPayload_Chunking {
	payload := SQSPayload_Chunking{
		JobID: jobID,
		S3Key: s3Key,
	}
	jsonBytes, _ := json.Marshal(payload)
	fmt.Println("🤖 Dummy SQS Send:", string(jsonBytes))
	return payload
}
