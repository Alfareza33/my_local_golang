package main

import (
	"encoding/json" // ✅ import json
	"fmt"
)

type SQSPayload_Import struct {
	JobID int `json:"schedule_id"`
}

// Fungsi kirim dummy SQS
func SendToImportSQS(jobID int) SQSPayload_Import {
	payload := SQSPayload_Import{
		JobID: jobID,
	}
	jsonBytes, _ := json.Marshal(payload)
	fmt.Println("🤖 Dummy SQS Send:", string(jsonBytes))
	return payload
}
