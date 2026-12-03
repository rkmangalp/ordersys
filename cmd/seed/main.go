// Command seed adds a small, repeatable sample catalog for local development.
package main

import (
	"context"
	"database/sql"
	"log"
	"os"
	"time"

	"github.com/rkmangalp/ordersys/internal/database"
)

type sampleProduct struct {
	id, sku, name, description, category string
	priceCents                           int
}

var samples = []sampleProduct{
	{"demo-0001", "DEMO-KB-001", "Mechanical Keyboard", "Compact wireless keyboard with tactile switches.", "Electronics", 8900},
	{"demo-0002", "DEMO-MS-002", "Wireless Mouse", "Rechargeable ergonomic mouse for everyday work.", "Electronics", 3450},
	{"demo-0003", "DEMO-HB-003", "USB-C Hub", "Seven-port hub with HDMI, USB, and card reader.", "Electronics", 4999},
	{"demo-0004", "DEMO-NB-004", "Grid Notebook", "A5 notebook with 160 dotted pages.", "Office", 1299},
	{"demo-0005", "DEMO-PN-005", "Gel Pen Set", "Set of six smooth-writing black ink pens.", "Office", 850},
	{"demo-0006", "DEMO-DS-006", "Adjustable Laptop Stand", "Aluminum stand with adjustable height and airflow.", "Office", 4200},
	{"demo-0007", "DEMO-BX-007", "Shipping Boxes — 10 Pack", "Recyclable corrugated boxes for small shipments.", "Packaging", 1850},
	{"demo-0008", "DEMO-TP-008", "Packing Tape — 3 Pack", "Clear heavy-duty tape for securely sealing cartons.", "Packaging", 975},
	{"demo-0009", "DEMO-LB-009", "Thermal Shipping Labels", "Roll of 250 adhesive shipping labels.", "Packaging", 2299},
	{"demo-0010", "DEMO-BT-010", "Insulated Water Bottle", "750 ml stainless steel bottle with a leakproof lid.", "Accessories", 2800},
	{"demo-0011", "DEMO-BG-011", "Everyday Backpack", "Lightweight backpack with a padded laptop compartment.", "Accessories", 6500},
	{"demo-0012", "DEMO-CB-012", "Cable Organizer Kit", "Reusable ties and clips to keep your desk organized.", "Accessories", 1150},
}

func seed(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range samples {
		// A matching SKU is deliberately left untouched. A second run is a no-op.
		_, err = tx.ExecContext(ctx, `INSERT INTO products
			(id, sku, name, description, category, price_cents)
			SELECT ?, ?, ?, ?, ?, ? FROM DUAL
			WHERE NOT EXISTS (SELECT 1 FROM products WHERE sku = ?)`,
			p.id, p.sku, p.name, p.description, p.category, p.priceCents, p.sku)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func main() {
	if os.Getenv("DATABASE_DSN") == "" {
		log.Fatal("Set DATABASE_DSN in this terminal to your local OrderSys database connection string first.")
	}
	db, err := database.NewConnection(database.DefaultConfig())
	if err != nil {
		log.Fatalf("Connect to MySQL: %v", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := seed(ctx, db); err != nil {
		log.Fatalf("Seed failed (transaction rolled back): %v", err)
	}
	log.Print("Sample catalog ready: 12 DEMO-* products across Electronics, Office, Packaging, and Accessories. Refresh the Products page.")
}
