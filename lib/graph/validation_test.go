package graph

import (
	"strings"
	"testing"
)

// TestRequirementValidation validates that the graph implementation meets all requirements
func TestRequirementValidation(t *testing.T) {
	g := NewGraph()

	t.Run("Requirement 1: Tables as Vertices", func(t *testing.T) {
		// Create a data warehouse table vertex
		orders := NewTableVertex()
		orders.Project = "analytics_dwh"
		orders.Dataset = "sales"
		orders.Name = "orders"
		orders.Description = "Sales orders table"

		if orders.Project != "analytics_dwh" {
			t.Error("Table should store project information")
		}
		if orders.Dataset != "sales" {
			t.Error("Table should store dataset information")
		}
		if orders.Name != "orders" {
			t.Error("Table should store name information")
		}

		g.AddTable("orders", orders)
		retrieved := g.GetTable("orders")
		if retrieved != orders {
			t.Error("Should be able to add and retrieve table vertices")
		}
	})

	t.Run("Requirement 2: Columns in Tables", func(t *testing.T) {
		// Tables should contain columns
		products := NewTableVertex()
		products.Name = "products"

		col1 := &Column{Name: "product_id", Type: "INT", Description: "Product identifier"}
		col2 := &Column{Name: "product_name", Type: "STRING", Description: "Product name"}

		products.AddColumn(col1)
		products.AddColumn(col2)

		if len(products.Columns) != 2 {
			t.Errorf("Expected 2 columns, got %d", len(products.Columns))
		}

		// Should be able to retrieve columns by name
		retrievedCol := products.GetColumn("product_id")
		if retrievedCol != col1 {
			t.Error("Should be able to retrieve column by name")
		}

		// Column should have reference to parent table
		if col1.Table != products {
			t.Error("Column should maintain reference to parent table")
		}
	})

	t.Run("Requirement 3: Create Edges from Source/Target Column Data", func(t *testing.T) {
		// Given: Source table and column, Target table and column
		sourceTable := NewTableVertex()
		sourceTable.Name = "source_table"
		sourceCol := &Column{Name: "src_col", Type: "STRING"}
		sourceTable.AddColumn(sourceCol)
		g.AddTable("source", sourceTable)

		targetTable := NewTableVertex()
		targetTable.Name = "target_table"
		targetCol := &Column{Name: "tgt_col", Type: "STRING"}
		targetTable.AddColumn(targetCol)
		g.AddTable("target", targetTable)

		// When: Creating edge from source to target
		edge := g.AddColumnEdge("source", "src_col", "target", "tgt_col")

		// Then: Edge should be created and registered
		if edge == nil {
			t.Fatal("Should be able to create edge from source/target data")
		}

		if edge.SourceColumn() != sourceCol {
			t.Error("Edge should reference correct source column")
		}

		if edge.DestinationColumn() != targetCol {
			t.Error("Edge should reference correct destination column")
		}

		// Edge should be registered in both columns
		if len(sourceCol.Outgoing) != 1 {
			t.Error("Source column should track outgoing edge")
		}

		if len(targetCol.Incoming) != 1 {
			t.Error("Target column should track incoming edge")
		}
	})

	t.Run("Requirement 4: Graph with Connected Nodes", func(t *testing.T) {
		// Create a multi-table lineage graph
		// raw_data -> staging -> production
		raw := NewTableVertex()
		raw.Name = "raw_data"
		rawCol := &Column{Name: "customer_id", Type: "STRING"}
		raw.AddColumn(rawCol)
		g.AddTable("raw", raw)

		staging := NewTableVertex()
		staging.Name = "staging_data"
		stagingCol := &Column{Name: "customer_id", Type: "STRING"}
		staging.AddColumn(stagingCol)
		g.AddTable("staging", staging)

		prod := NewTableVertex()
		prod.Name = "production_data"
		prodCol := &Column{Name: "customer_id", Type: "STRING"}
		prod.AddColumn(prodCol)
		g.AddTable("prod", prod)

		// Create lineage connections
		g.AddColumnEdge("raw", "customer_id", "staging", "customer_id")
		g.AddColumnEdge("staging", "customer_id", "prod", "customer_id")

		// Verify graph structure
		if g.TableCount() < 5 { // Including tables from previous tests
			t.Error("Graph should contain multiple tables")
		}

		// Verify connections exist
		if raw.OutDegree() != 1 {
			t.Error("Raw table should have outgoing connection")
		}

		if staging.InDegree() != 1 || staging.OutDegree() != 1 {
			t.Error("Staging table should have both incoming and outgoing connections")
		}

		if prod.InDegree() != 1 {
			t.Error("Production table should have incoming connection")
		}
	})

	t.Run("Requirement 5: Trace Column Lineage Across Tables", func(t *testing.T) {
		// Create a lineage chain: A -> B -> C -> D
		tableA := NewTableVertex()
		tableA.Name = "table_a"
		colA := &Column{Name: "user_id", Type: "INT"}
		tableA.AddColumn(colA)
		g.AddTable("A", tableA)

		tableB := NewTableVertex()
		tableB.Name = "table_b"
		colB := &Column{Name: "user_id", Type: "INT"}
		tableB.AddColumn(colB)
		g.AddTable("B", tableB)

		tableC := NewTableVertex()
		tableC.Name = "table_c"
		colC := &Column{Name: "user_id", Type: "INT"}
		tableC.AddColumn(colC)
		g.AddTable("C", tableC)

		tableD := NewTableVertex()
		tableD.Name = "table_d"
		colD := &Column{Name: "user_id", Type: "INT"}
		tableD.AddColumn(colD)
		g.AddTable("D", tableD)

		// Create edges A->B->C->D
		g.AddColumnEdge("A", "user_id", "B", "user_id")
		g.AddColumnEdge("B", "user_id", "C", "user_id")
		g.AddColumnEdge("C", "user_id", "D", "user_id")

		// Forward lineage tracing from A
		forwardLineage := g.TraceLineage("A", "user_id")
		if len(forwardLineage) != 4 {
			t.Errorf("Forward lineage from A should include 4 columns (A->B->C->D), got %d", len(forwardLineage))
		}

		// Verify the order
		if forwardLineage[0] != colA || forwardLineage[1] != colB || 
		   forwardLineage[2] != colC || forwardLineage[3] != colD {
			t.Error("Forward lineage should traverse in correct order")
		}

		// Backward lineage tracing from D
		backwardLineage := g.TraceLineageBackward("D", "user_id")
		if len(backwardLineage) != 4 {
			t.Errorf("Backward lineage from D should include 4 columns (D->C->B->A), got %d", len(backwardLineage))
		}

		// First element should be D itself
		if backwardLineage[0] != colD {
			t.Error("Backward lineage should start from the specified column")
		}
	})

	t.Run("Requirement 6: Visualization/Display", func(t *testing.T) {
		// Should be able to display table information with connections
		displayTable := NewTableVertex()
		displayTable.Project = "dwh"
		displayTable.Dataset = "sales"
		displayTable.Name = "orders"
		displayTable.Description = "Order transactions"

		col1 := &Column{Name: "order_id", Type: "INT", Description: "Order ID"}
		col2 := &Column{Name: "customer_id", Type: "INT", Description: "Customer ID"}
		displayTable.AddColumn(col1)
		displayTable.AddColumn(col2)

		output := displayTable.Show()
		
		// Verify output contains table information
		if !strings.Contains(output, "dwh.sales.orders") {
			t.Error("Display should show fully qualified table name")
		}

		if !strings.Contains(output, "Order transactions") {
			t.Error("Display should show table description")
		}

		if !strings.Contains(output, "order_id") || !strings.Contains(output, "customer_id") {
			t.Error("Display should show column names")
		}

		if !strings.Contains(output, "INT") {
			t.Error("Display should show column types")
		}
	})

	t.Run("Requirement 7: Handle Missing Tables/Columns Gracefully", func(t *testing.T) {
		// Should return nil for non-existent tables
		if g.GetTable("non_existent_table") != nil {
			t.Error("Should return nil for non-existent tables")
		}

		// Should return nil for non-existent columns
		testTable := NewTableVertex()
		testTable.Name = "test"
		if testTable.GetColumn("non_existent_column") != nil {
			t.Error("Should return nil for non-existent columns")
		}

		// Should return nil edge for invalid source/target
		edge := g.AddColumnEdge("invalid_src", "col", "invalid_dst", "col")
		if edge != nil {
			t.Error("Should return nil edge for invalid tables")
		}

		// Lineage trace on non-existent should return empty
		lineage := g.TraceLineage("non_existent", "column")
		if len(lineage) != 0 {
			t.Error("Should return empty lineage for non-existent table/column")
		}
	})
}

// TestComplexLineageScenario tests a realistic data warehouse lineage scenario
func TestComplexLineageScenario(t *testing.T) {
	g := NewGraph()

	// Scenario: E-commerce data pipeline
	// raw_orders -> clean_orders -> order_facts -> daily_sales_report
	//                            \-> customer_orders_summary

	// Layer 1: Raw
	rawOrders := NewTableVertex()
	rawOrders.Project = "ecommerce"
	rawOrders.Dataset = "raw"
	rawOrders.Name = "raw_orders"
	rawOrderID := &Column{Name: "order_id", Type: "STRING"}
	rawCustomerID := &Column{Name: "customer_id", Type: "STRING"}
	rawAmount := &Column{Name: "amount", Type: "DECIMAL"}
	rawOrders.AddColumn(rawOrderID)
	rawOrders.AddColumn(rawCustomerID)
	rawOrders.AddColumn(rawAmount)
	g.AddTable("raw_orders", rawOrders)

	// Layer 2: Cleaned
	cleanOrders := NewTableVertex()
	cleanOrders.Project = "ecommerce"
	cleanOrders.Dataset = "staging"
	cleanOrders.Name = "clean_orders"
	cleanOrderID := &Column{Name: "order_id", Type: "STRING"}
	cleanCustomerID := &Column{Name: "customer_id", Type: "STRING"}
	cleanAmount := &Column{Name: "order_amount", Type: "DECIMAL"}
	cleanOrders.AddColumn(cleanOrderID)
	cleanOrders.AddColumn(cleanCustomerID)
	cleanOrders.AddColumn(cleanAmount)
	g.AddTable("clean_orders", cleanOrders)

	// Layer 3: Facts
	orderFacts := NewTableVertex()
	orderFacts.Project = "ecommerce"
	orderFacts.Dataset = "marts"
	orderFacts.Name = "order_facts"
	factOrderID := &Column{Name: "order_id", Type: "STRING"}
	factCustomerID := &Column{Name: "customer_id", Type: "STRING"}
	factAmount := &Column{Name: "total_amount", Type: "DECIMAL"}
	orderFacts.AddColumn(factOrderID)
	orderFacts.AddColumn(factCustomerID)
	orderFacts.AddColumn(factAmount)
	g.AddTable("order_facts", orderFacts)

	// Layer 4a: Daily Report
	dailySales := NewTableVertex()
	dailySales.Project = "ecommerce"
	dailySales.Dataset = "reports"
	dailySales.Name = "daily_sales_report"
	reportAmount := &Column{Name: "daily_total", Type: "DECIMAL"}
	dailySales.AddColumn(reportAmount)
	g.AddTable("daily_sales", dailySales)

	// Layer 4b: Customer Summary
	customerSummary := NewTableVertex()
	customerSummary.Project = "ecommerce"
	customerSummary.Dataset = "reports"
	customerSummary.Name = "customer_orders_summary"
	summaryCustomerID := &Column{Name: "customer_id", Type: "STRING"}
	summaryAmount := &Column{Name: "total_spent", Type: "DECIMAL"}
	customerSummary.AddColumn(summaryCustomerID)
	customerSummary.AddColumn(summaryAmount)
	g.AddTable("customer_summary", customerSummary)

	// Create lineage edges
	// raw -> clean
	g.AddColumnEdge("raw_orders", "order_id", "clean_orders", "order_id")
	g.AddColumnEdge("raw_orders", "customer_id", "clean_orders", "customer_id")
	g.AddColumnEdge("raw_orders", "amount", "clean_orders", "order_amount")

	// clean -> facts
	g.AddColumnEdge("clean_orders", "order_id", "order_facts", "order_id")
	g.AddColumnEdge("clean_orders", "customer_id", "order_facts", "customer_id")
	g.AddColumnEdge("clean_orders", "order_amount", "order_facts", "total_amount")

	// facts -> reports (branching)
	g.AddColumnEdge("order_facts", "total_amount", "daily_sales", "daily_total")
	g.AddColumnEdge("order_facts", "customer_id", "customer_summary", "customer_id")
	g.AddColumnEdge("order_facts", "total_amount", "customer_summary", "total_spent")

	// Test: Trace amount from raw to all downstream
	amountLineage := g.TraceLineage("raw_orders", "amount")
	if len(amountLineage) != 5 {
		t.Errorf("Amount should flow through 5 columns, got %d", len(amountLineage))
	}

	// Test: Backward trace from customer_summary to raw
	backwardFromSummary := g.TraceLineageBackward("customer_summary", "total_spent")
	if len(backwardFromSummary) < 3 {
		t.Errorf("Backward trace should find at least 3 columns, got %d", len(backwardFromSummary))
	}

	// Verify table structure is intact
	if g.TableCount() != 5 {
		t.Errorf("Expected 5 tables in scenario, got %d", g.TableCount())
	}

	// Verify branching works (order_facts has 2 outgoing paths)
	if orderFacts.OutDegree() != 3 {
		t.Errorf("order_facts should have 3 outgoing edges, got %d", orderFacts.OutDegree())
	}
}
