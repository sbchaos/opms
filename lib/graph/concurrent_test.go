package graph

import (
	"fmt"
	"sync"
	"testing"
)

// TestConcurrentGraphConstruction tests building the graph with multiple goroutines
func TestConcurrentGraphConstruction(t *testing.T) {
	g := NewGraph()
	var wg sync.WaitGroup

	// Number of concurrent workers simulating parallel file parsing
	numWorkers := 10
	tablesPerWorker := 5

	// Concurrently add tables
	wg.Add(numWorkers)
	for i := 0; i < numWorkers; i++ {
		workerID := i
		go func() {
			defer wg.Done()
			for j := 0; j < tablesPerWorker; j++ {
				tableName := fmt.Sprintf("table_%d_%d", workerID, j)
				table := NewTableVertex()
				table.Project = "test_project"
				table.Dataset = fmt.Sprintf("dataset_%d", workerID)
				table.Name = tableName

				// Add columns to table
				col1 := &Column{Name: "id", Type: "INT"}
				col2 := &Column{Name: "name", Type: "STRING"}
				col3 := &Column{Name: "value", Type: "DECIMAL"}
				
				table.AddColumn(col1)
				table.AddColumn(col2)
				table.AddColumn(col3)

				g.AddTable(tableName, table)
			}
		}()
	}

	wg.Wait()

	// Verify all tables were added
	expectedTables := numWorkers * tablesPerWorker
	if g.TableCount() != expectedTables {
		t.Errorf("Expected %d tables, got %d", expectedTables, g.TableCount())
	}

	// Verify table structure
	allTables := g.GetAllTables()
	if len(allTables) != expectedTables {
		t.Errorf("GetAllTables returned %d tables, expected %d", len(allTables), expectedTables)
	}
}

// TestConcurrentEdgeCreation tests creating edges concurrently
func TestConcurrentEdgeCreation(t *testing.T) {
	g := NewGraph()

	// Create tables first
	numTables := 20
	for i := 0; i < numTables; i++ {
		table := NewTableVertex()
		table.Name = fmt.Sprintf("table_%d", i)
		col := &Column{Name: "id", Type: "INT"}
		table.AddColumn(col)
		g.AddTable(table.Name, table)
	}

	// Concurrently create edges between tables
	var wg sync.WaitGroup
	numWorkers := 10

	wg.Add(numWorkers)
	for i := 0; i < numWorkers; i++ {
		workerID := i
		go func() {
			defer wg.Done()
			// Each worker creates edges between consecutive tables
			for j := 0; j < numTables-1; j++ {
				srcTable := fmt.Sprintf("table_%d", j)
				dstTable := fmt.Sprintf("table_%d", j+1)
				edge := g.AddColumnEdge(srcTable, "id", dstTable, "id")
				if edge == nil && j < numTables-1 {
					// Some edges might be nil due to race conditions, but shouldn't crash
					t.Logf("Worker %d: Could not create edge %s -> %s", workerID, srcTable, dstTable)
				}
			}
		}()
	}

	wg.Wait()

	// Verify graph structure is intact (no panics occurred)
	if g.TableCount() != numTables {
		t.Errorf("Expected %d tables after edge creation, got %d", numTables, g.TableCount())
	}

	// Verify we can query the graph
	table0 := g.GetTable("table_0")
	if table0 == nil {
		t.Fatal("Could not retrieve table_0")
	}

	// The first table should have outgoing edges
	if table0.OutDegree() == 0 {
		t.Error("table_0 should have outgoing edges")
	}
}

// TestConcurrentComplexScenario simulates realistic parallel file parsing
func TestConcurrentComplexScenario(t *testing.T) {
	g := NewGraph()
	var wg sync.WaitGroup

	// Simulate parsing 3 layers of tables concurrently
	// Layer 1: Raw tables (5 tables)
	// Layer 2: Staging tables (5 tables)
	// Layer 3: Production tables (5 tables)

	numTables := 5

	// Phase 1: Create all tables concurrently
	wg.Add(3)

	// Create raw tables
	go func() {
		defer wg.Done()
		for i := 0; i < numTables; i++ {
			table := NewTableVertex()
			table.Project = "warehouse"
			table.Dataset = "raw"
			table.Name = fmt.Sprintf("raw_table_%d", i)
			table.AddColumn(&Column{Name: "id", Type: "INT"})
			table.AddColumn(&Column{Name: "data", Type: "STRING"})
			g.AddTable(fmt.Sprintf("raw_%d", i), table)
		}
	}()

	// Create staging tables
	go func() {
		defer wg.Done()
		for i := 0; i < numTables; i++ {
			table := NewTableVertex()
			table.Project = "warehouse"
			table.Dataset = "staging"
			table.Name = fmt.Sprintf("staging_table_%d", i)
			table.AddColumn(&Column{Name: "id", Type: "INT"})
			table.AddColumn(&Column{Name: "data", Type: "STRING"})
			g.AddTable(fmt.Sprintf("staging_%d", i), table)
		}
	}()

	// Create production tables
	go func() {
		defer wg.Done()
		for i := 0; i < numTables; i++ {
			table := NewTableVertex()
			table.Project = "warehouse"
			table.Dataset = "prod"
			table.Name = fmt.Sprintf("prod_table_%d", i)
			table.AddColumn(&Column{Name: "id", Type: "INT"})
			table.AddColumn(&Column{Name: "data", Type: "STRING"})
			g.AddTable(fmt.Sprintf("prod_%d", i), table)
		}
	}()

	wg.Wait()

	// Phase 2: Create edges concurrently (simulating lineage discovery)
	wg.Add(2)

	// Create raw -> staging edges
	go func() {
		defer wg.Done()
		for i := 0; i < numTables; i++ {
			g.AddColumnEdge(fmt.Sprintf("raw_%d", i), "id", fmt.Sprintf("staging_%d", i), "id")
			g.AddColumnEdge(fmt.Sprintf("raw_%d", i), "data", fmt.Sprintf("staging_%d", i), "data")
		}
	}()

	// Create staging -> prod edges
	go func() {
		defer wg.Done()
		for i := 0; i < numTables; i++ {
			g.AddColumnEdge(fmt.Sprintf("staging_%d", i), "id", fmt.Sprintf("prod_%d", i), "id")
			g.AddColumnEdge(fmt.Sprintf("staging_%d", i), "data", fmt.Sprintf("prod_%d", i), "data")
		}
	}()

	wg.Wait()

	// Verify graph integrity
	expectedTables := numTables * 3
	if g.TableCount() != expectedTables {
		t.Errorf("Expected %d tables, got %d", expectedTables, g.TableCount())
	}

	// Verify lineage tracing works (single-threaded query after construction)
	for i := 0; i < numTables; i++ {
		lineage := g.TraceLineage(fmt.Sprintf("raw_%d", i), "id")
		if len(lineage) != 3 {
			t.Errorf("Expected lineage of 3 for raw_%d, got %d", i, len(lineage))
		}
	}

	// Test backward tracing
	for i := 0; i < numTables; i++ {
		backward := g.TraceLineageBackward(fmt.Sprintf("prod_%d", i), "id")
		if len(backward) != 3 {
			t.Errorf("Expected backward lineage of 3 for prod_%d, got %d", i, len(backward))
		}
	}
}

// TestRaceConditionDetection runs with -race flag to detect data races
func TestRaceConditionDetection(t *testing.T) {
	g := NewGraph()
	var wg sync.WaitGroup

	// Concurrent reads and writes
	wg.Add(3)

	// Writer 1: Add tables
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			table := NewTableVertex()
			table.Name = fmt.Sprintf("table_%d", i)
			table.AddColumn(&Column{Name: "col1", Type: "INT"})
			g.AddTable(fmt.Sprintf("t_%d", i), table)
		}
	}()

	// Writer 2: Add edges
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			// Try to create edges (some might fail if tables not yet created)
			g.AddColumnEdge(fmt.Sprintf("t_%d", i), "col1", fmt.Sprintf("t_%d", i+1), "col1")
		}
	}()

	// Reader: Query tables
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = g.GetTable(fmt.Sprintf("t_%d", i))
			_ = g.TableCount()
			_ = g.GetAllTables()
		}
	}()

	wg.Wait()
}

// TestConcurrentColumnAddition tests adding columns to a table concurrently
func TestConcurrentColumnAddition(t *testing.T) {
	table := NewTableVertex()
	table.Name = "test_table"

	var wg sync.WaitGroup
	numWorkers := 10
	colsPerWorker := 10

	wg.Add(numWorkers)
	for i := 0; i < numWorkers; i++ {
		workerID := i
		go func() {
			defer wg.Done()
			for j := 0; j < colsPerWorker; j++ {
				col := &Column{
					Name: fmt.Sprintf("col_%d_%d", workerID, j),
					Type: "STRING",
				}
				table.AddColumn(col)
			}
		}()
	}

	wg.Wait()

	// Verify all columns were added
	expectedCols := numWorkers * colsPerWorker
	actualCols := len(table.Columns)
	if actualCols != expectedCols {
		t.Errorf("Expected %d columns, got %d", expectedCols, actualCols)
	}
}

// BenchmarkConcurrentGraphBuild benchmarks concurrent graph construction
func BenchmarkConcurrentGraphBuild(b *testing.B) {
	for i := 0; i < b.N; i++ {
		g := NewGraph()
		var wg sync.WaitGroup

		numWorkers := 4
		tablesPerWorker := 25

		wg.Add(numWorkers)
		for w := 0; w < numWorkers; w++ {
			workerID := w
			go func() {
				defer wg.Done()
				for t := 0; t < tablesPerWorker; t++ {
					table := NewTableVertex()
					table.Name = fmt.Sprintf("table_%d_%d", workerID, t)
					table.AddColumn(&Column{Name: "id", Type: "INT"})
					g.AddTable(fmt.Sprintf("t_%d_%d", workerID, t), table)
				}
			}()
		}

		wg.Wait()
	}
}
