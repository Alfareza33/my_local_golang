package main

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/lib/pq" // driver Postgres
	"github.com/xuri/excelize/v2"
)

type SQSPayload_Combiner struct {
	JobID int
}

var db *sql.DB

func init() {
	var err error
	// ganti sesuai konfigurasi RDS Anda
	connStr := "host=localhost port=5432 user=myuser password=mypass dbname=mydb sslmode=disable"
	db, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal("❌ Cannot connect to DB:", err)
	}
}

// RunCombiner menggabungkan semua CSV invalid untuk JobID
func RunCombiner(payload SQSPayload_Combiner) string {
	fmt.Printf("🚀 RunCombiner JobID=%d\n", payload.JobID)

	// Step 1: Update status → Combining
	_, err := db.Exec(`
        UPDATE import_export_history 
        SET status = $1, updated_at = $2 
        WHERE job_id = $3
    `, "Combining", time.Now(), payload.JobID)
	if err != nil {
		log.Println("❌ Failed update status Combining:", err)
	} else {
		fmt.Println("📌 Job status updated to Combining")
	}

	// buka import_chunk.xlsx untuk cek file chunk
	f, err := excelize.OpenFile("import_chunk.xlsx")
	if err != nil {
		log.Println("❌ Error buka import_chunk.xlsx:", err)
		return ""
	}
	sheet := "Sheet1"
	rows, err := f.GetRows(sheet)
	if err != nil {
		log.Println("❌ Error baca import_chunk.xlsx:", err)
		return ""
	}

	// buat folder output gabungan
	outputDir := fmt.Sprintf("control-tower-bucket-combiner/%d", payload.JobID)
	if _, err := os.Stat(outputDir); os.IsNotExist(err) {
		err = os.MkdirAll(outputDir, 0755)
		if err != nil {
			log.Fatal("❌ Error buat folder combiner:", err)
		}
	}
	outputFile := filepath.Join(outputDir, fmt.Sprintf("invalid_%d.csv", payload.JobID))

	out, err := os.Create(outputFile)
	if err != nil {
		log.Fatal("❌ Error buat file gabungan:", err)
	}
	defer out.Close()
	writer := csv.NewWriter(out)
	defer writer.Flush()

	var wroteHeader bool
	totalInvalid := 0

	// loop semua chunk CSV di import_chunk.xlsx
	for i, row := range rows {
		if i == 0 {
			continue
		}
		if len(row) < 6 {
			continue
		}

		jobID := row[0]
		chunkPath := row[2]
		validateStatus := strings.ToLower(row[3])

		// hanya ambil invalid
		if jobID == fmt.Sprintf("%d", payload.JobID) && validateStatus == "invalid" {
			fmt.Println("🔎 Found invalid chunk:", chunkPath)

			file, err := os.Open(chunkPath)
			if err != nil {
				log.Println("❌ Gagal buka CSV:", chunkPath, err)
				continue
			}
			reader := csv.NewReader(file)
			records, err := reader.ReadAll()
			file.Close()
			if err != nil {
				log.Println("❌ Error baca CSV:", chunkPath, err)
				continue
			}

			for j, rec := range records {
				if j == 0 {
					if !wroteHeader {
						writer.Write(rec) // tulis header sekali saja
						wroteHeader = true
					}
					continue
				}
				writer.Write(rec)
				totalInvalid++
			}
		}
	}

	writer.Flush()
	fmt.Printf("✅ Gabungan invalid selesai: %s (total %d rows)\n", outputFile, totalInvalid)

	// simulasi upload ke S3 (lokal saja)
	s3Dir := "s3-bucket"
	if _, err := os.Stat(s3Dir); os.IsNotExist(err) {
		os.MkdirAll(s3Dir, 0755)
	}
	s3Path := filepath.Join(s3Dir, fmt.Sprintf("invalid_job_%d_%d.csv", payload.JobID, time.Now().Unix()))
	if err := os.Rename(outputFile, s3Path); err != nil {
		log.Fatal("❌ Error simpan ke S3 folder:", err)
	}
	fmt.Println("📤 Uploaded to S3 (simulasi):", s3Path)

	// Step 2: Update status → FinishedCombining + path
	_, err = db.Exec(`
        UPDATE import_export_history 
        SET status = $1, s3_path = $2, updated_at = $3
        WHERE job_id = $4
    `, "FinishedCombining", s3Path, time.Now(), payload.JobID)
	if err != nil {
		log.Println("❌ Failed update status FinishedCombining:", err)
	} else {
		fmt.Println("✅ Job status updated to FinishedCombining with S3 path:", s3Path)
	}

	return s3Path
}