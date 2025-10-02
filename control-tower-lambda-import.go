package main

import (
	"encoding/csv"
	"fmt"
	"log"
	"os"

	"github.com/xuri/excelize/v2"
)

type ImportChunkRow struct {
	ID             string
	ScheduleID     string
	S3Key          string
	ValidateStatus string
	ImportStatus   string
	Bucket         string
}

func RunImport(payload SQSPayload_Import) []ImportChunkRow {
	// Buka import_chunk.xlsx
	f, err := excelize.OpenFile("import_chunk.xlsx")
	if err != nil {
		log.Println("❌ Error membuka import_chunk.xlsx:", err)
		return nil
	}

	sheet := "Sheet1"
	rows, err := f.GetRows(sheet)
	if err != nil {
		log.Println("❌ Error membaca rows:", err)
		return nil
	}

	// Buka / buat Excel tujuan produk_supplier.xlsx
	prodFile := "produk_supplier.xlsx"
	var fProd *excelize.File
	if _, err := os.Stat(prodFile); os.IsNotExist(err) {
		fProd = excelize.NewFile()
		sheetProd := "Sheet1"
		fProd.SetSheetName("Sheet1", sheetProd)
		// header sesuai kebutuhan
		headers := []string{"id", "supplier", "supplier_salespoint_code", "sku_id", "sku_name", "image", "unit_price", "stocks", "aliases", "show_first", "display_sort", "karton", "bal", "slof", "stick", "sub_family", "max_allocation", "sub_family_display_sort", "offering", "status", "created_at", "updated_at", "deleted_at", "supplier_to_be", "area_code", "category", "updated_by", "created_by"}
		for i, h := range headers {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			fProd.SetCellValue(sheetProd, cell, h)
		}
	} else {
		fProd, err = excelize.OpenFile(prodFile)
		if err != nil {
			log.Println("❌ Error membuka produk_supplier.xlsx:", err)
			return nil
		}
	}
	sheetProd := "Sheet1"
	prodRows, _ := fProd.GetRows(sheetProd)
	startRow := len(prodRows) + 1

	var chunks []ImportChunkRow

	// Loop dari baris ke-2 (skip header import_chunk.xlsx)
	for i, row := range rows {
		if i == 0 {
			continue
		}
		if len(row) < 6 {
			continue
		}

		if row[1] == fmt.Sprintf("%d", payload.JobID) {
			chunk := ImportChunkRow{
				ID:             row[0],
				ScheduleID:     row[1],
				S3Key:          row[2],
				ValidateStatus: row[3],
				ImportStatus:   row[4],
				Bucket:         row[5],
			}
			chunks = append(chunks, chunk)

			// --- baca CSV sesuai S3Key ---
			fmt.Println("🔹 Processing CSV:", chunk.S3Key)
			file, err := os.Open(chunk.S3Key)
			if err != nil {
				log.Println("❌ Error membuka CSV:", chunk.S3Key, err)
				continue
			}
			reader := csv.NewReader(file)
			records, err := reader.ReadAll()
			if err != nil {
				log.Println("❌ Error membaca CSV:", chunk.S3Key, err)
				file.Close()
				continue
			}
			file.Close()

			// Tulis ke produk_supplier.xlsx
			for j, r := range records {
				if j == 0 {
					continue // skip header CSV
				}
				for colIdx, val := range r {
					cell, _ := excelize.CoordinatesToCellName(colIdx+1, startRow)
					fProd.SetCellValue(sheetProd, cell, val)
				}
				startRow++
			}
		}
	}

	// Simpan Excel
	if err := fProd.Save(); err != nil {
		log.Println("❌ Error saving produk_supplier.xlsx:", err)
	} else {
		fmt.Println("✅ Data CSV berhasil disimpan ke produk_supplier.xlsx")
	}

	fmt.Printf("📥 Ditemukan %d chunk untuk schedule_id=%d\n", len(chunks), payload.JobID)
	return chunks
}
