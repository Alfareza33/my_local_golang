package main

import "fmt"

func main() {
	// Step 1: kirim dummy ke SQS
	payloadChunking := SendToChunkingSQS(1, "s3_key")

	// Step 2: pecah jadi chunk
	jobs := RunChunking(payloadChunking)
	fmt.Println(jobs)

	payloadImport := SendToImportSQS(1)
	// Step 3: import data
	RunImport(payloadImport)
}
