package main

import (
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"sync"

	"github.com/xuri/excelize/v2"
)

type Job struct {
	ID        int
	ChunkFile string // path hasil chunk (CSV)
	Status    string
}

// Fungsi chunking slice rows
func chunk(rows [][]string, size int) [][][]string {
	var chunks [][][]string
	for len(rows) > size {
		chunks = append(chunks, rows[:size])
		rows = rows[size:]
	}
	chunks = append(chunks, rows)
	return chunks
}

func RunChunking(payload SQSPayload_Chunking) []Job {
	fmt.Printf("🚀 RunChunking with JobID=%d, S3Key=%s\n", payload.JobID, payload.S3Key)

	// Buka Excel sumber data
	f, err := excelize.OpenFile("data.xlsx")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	rows, err := f.GetRows("Sheet1")
	if err != nil {
		log.Fatal(err)
	}

	if len(rows) <= 1 {
		fmt.Println("No data")
		return nil
	}

	header := rows[0]
	dataRows := rows[1:]

	// Potong per 1000 baris
	chunks := chunk(dataRows, 1000)

	// Buat folder output per JobID
	outputDir := fmt.Sprintf("control-tower-bucket-chunking/%d", payload.JobID)
	if _, err := os.Stat(outputDir); os.IsNotExist(err) {
		err = os.MkdirAll(outputDir, 0755)
		if err != nil {
			log.Fatal("Error creating output dir:", err)
		}
	}

	// Buka / buat import_chunk.xlsx
	importExcel := "import_chunk.xlsx"
	var fChunk *excelize.File
	if _, err := os.Stat(importExcel); os.IsNotExist(err) {
		fChunk = excelize.NewFile()
		sheet := "Sheet1"
		fChunk.SetSheetName("Sheet1", sheet)
		headers := []string{"id", "schedule_id", "s3_key", "validate_status", "import_status", "bucket"}
		for i, h := range headers {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			fChunk.SetCellValue(sheet, cell, h)
		}
	} else {
		fChunk, err = excelize.OpenFile(importExcel)
		if err != nil {
			log.Fatal("Error opening import_chunk.xlsx:", err)
		}
	}
	sheet := "Sheet1"
	rowsChunk, _ := fChunk.GetRows(sheet)
	startRow := len(rowsChunk) + 1

	// Buka scheduled_import.xlsx
	schedFile := "scheduled_import.xlsx"
	fSched, err := excelize.OpenFile(schedFile)
	if err != nil {
		log.Println("❌ Error opening scheduled_import.xlsx:", err)
	}
	sheetSched := "Sheet1"

	var wg sync.WaitGroup
	var mu sync.Mutex
	var jobChunks []Job

	for i, c := range chunks {
		wg.Add(1)
		go func(idx int, chunkRows [][]string) {
			defer wg.Done()

			// Nama CSV chunk
			filename := fmt.Sprintf("%s/chunk_%d.csv", outputDir, idx+1)

			// Tulis CSV
			file, err := os.Create(filename)
			if err != nil {
				log.Println("Error creating file:", err)
				return
			}
			writer := csv.NewWriter(file)
			defer file.Close()
			defer writer.Flush()

			if err := writer.Write(header); err != nil {
				log.Println("Error writing header:", err)
				return
			}
			for _, r := range chunkRows {
				if err := writer.Write(r); err != nil {
					log.Println("Error writing row:", err)
				}
			}

			fmt.Printf("✅ JobID %d | Chunk %d (%d rows) saved to %s\n",
				payload.JobID, idx+1, len(chunkRows), filename)

			// Update import_chunk.xlsx
			mu.Lock()
			defer mu.Unlock()

			// Cek duplikasi
			exists := false
			rowsChunk, _ := fChunk.GetRows(sheet)
			for _, row := range rowsChunk[1:] { // skip header
				if len(row) >= 3 && row[0] == fmt.Sprintf("%d", payload.JobID) && row[2] == filename {
					exists = true
					break
				}
			}

			if !exists {
				fChunk.SetCellValue(sheet, fmt.Sprintf("A%d", startRow), payload.JobID)
				fChunk.SetCellValue(sheet, fmt.Sprintf("B%d", startRow), payload.JobID)
				fChunk.SetCellValue(sheet, fmt.Sprintf("C%d", startRow), filename)
				fChunk.SetCellValue(sheet, fmt.Sprintf("D%d", startRow), "Waiting")
				fChunk.SetCellValue(sheet, fmt.Sprintf("E%d", startRow), "Waiting")
				fChunk.SetCellValue(sheet, fmt.Sprintf("F%d", startRow), outputDir)
				startRow++

				if err := fChunk.SaveAs(importExcel); err != nil {
					log.Println("Error saving import_chunk.xlsx:", err)
				}
			}

			jobChunks = append(jobChunks, Job{
				ID:        payload.JobID,
				ChunkFile: filename,
				Status:    "Pending",
			})
		}(i, c)
	}

	wg.Wait()

	// Update scheduled_import.xlsx total_chunk
	if fSched != nil {
		rowsSched, _ := fSched.GetRows(sheetSched)
		for rowIdx, row := range rowsSched {
			if rowIdx == 0 {
				continue
			}
			if len(row) > 0 && row[0] == fmt.Sprintf("%d", payload.JobID) {
				col, _ := excelize.ColumnNumberToName(6) // kolom total_chunk
				cell := fmt.Sprintf("%s%d", col, rowIdx+1)
				fSched.SetCellValue(sheetSched, cell, len(chunks))
				break
			}
		}
		if err := fSched.Save(); err != nil {
			log.Println("❌ Error saving scheduled_import.xlsx:", err)
		} else {
			fmt.Printf("✅ scheduled_import.xlsx updated total_chunk=%d for JobID=%d\n", len(chunks), payload.JobID)
		}
	}

	fmt.Printf("🎯 All chunks processed & saved under JobID folder: %d\n", payload.JobID)
	return jobChunks
}
