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

	// Step 4: jalankan combiner (gabungkan invalid)
	payloadCombiner := SQSPayload_Combiner{JobID: 1}
	finalS3Path := RunCombiner(payloadCombiner)
	fmt.Println("🎯 Final Invalid Combined File uploaded to:", finalS3Path)
	
}
