// Command assistant-mcp exposes the assistant's catalog tools as an MCP
// server (Model Context Protocol, official go-sdk) over stdio (roadmap
// stage 7.1): search_products, get_product, check_stock, validate_pc_build.
// Any MCP client (Claude Desktop, IDE agents, future assistants) reaches
// the same read-only catalog surface the chat brain uses — no model
// involved, the tools are the product.
//
// The server speaks to the catalog/inventory gRPC services directly; the
// chat orchestrator is not in the loop. Env:
//
//	MCP_CATALOG_ADDR    default localhost:50051
//	MCP_INVENTORY_ADDR  default localhost:50052
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/adapter/secondary/cataloggrpc"
	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/adapter/secondary/inventorygrpc"
	usecase "github.com/someguy3021/hypermarket-platform/services/assistant/internal/usecase/assistant"
)

const toolTimeoutSeconds = 5

func main() {
	if err := run(); err != nil {
		slog.Error("assistant-mcp exited with error", "error", err)
		os.Exit(1)
	}
}

type searchInput struct {
	Query string `json:"query" jsonschema:"поисковый запрос на русском"`
	Max   int    `json:"max,omitempty" jsonschema:"сколько товаров вернуть (по умолчанию 8)"`
}

type idInput struct {
	ProductID string `json:"product_id" jsonschema:"id товара из search_products"`
}

type skuInput struct {
	SKU string `json:"sku" jsonschema:"sku товара"`
}

type buildInput struct {
	CPU         string `json:"cpu,omitempty" jsonschema:"sku процессора"`
	Motherboard string `json:"motherboard,omitempty" jsonschema:"sku материнской платы"`
	RAM         string `json:"ram,omitempty" jsonschema:"sku оперативной памяти"`
	GPU         string `json:"gpu,omitempty" jsonschema:"sku видеокарты"`
	PSU         string `json:"psu,omitempty" jsonschema:"sku блока питания"`
	SSD         string `json:"ssd,omitempty" jsonschema:"sku накопителя"`
	Case        string `json:"case,omitempty" jsonschema:"sku корпуса"`
}

func run() error {
	catalog, err := cataloggrpc.New(getenv("MCP_CATALOG_ADDR", "localhost:50051"), toolTimeoutSeconds*1e9)
	if err != nil {
		return err
	}
	defer catalog.Close()
	inventory, err := inventorygrpc.New(getenv("MCP_INVENTORY_ADDR", "localhost:50052"), toolTimeoutSeconds*1e9)
	if err != nil {
		return err
	}
	defer inventory.Close()
	// The MCP surface is read-only by design — no cart port and no LLM
	// (the tools work without a model).
	toolbox := usecase.NewService(usecase.Deps{
		Catalog:   catalog,
		Inventory: inventory,
	}, usecase.Options{})

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "hypermarket-assistant-tools",
		Version: "0.1.0",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_products",
		Description: "Поиск товаров по каталогу Hypermarket: карточки с ценой и характеристиками.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in searchInput) (*mcp.CallToolResult, any, error) {
		digest, err := toolbox.Search(ctx, in.Query, in.Max)
		if err != nil {
			return nil, nil, err
		}
		return textResult(digest), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_product",
		Description: "Полная карточка одного товара по id (характеристики, цена).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in idInput) (*mcp.CallToolResult, any, error) {
		digest, err := toolbox.GetProduct(ctx, in.ProductID)
		if err != nil {
			return nil, nil, err
		}
		return textResult(digest), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "check_stock",
		Description: "Доступный остаток товара на складе по sku.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in skuInput) (*mcp.CallToolResult, any, error) {
		digest := toolbox.CheckStock(ctx, in.SKU)
		return textResult(digest), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "validate_pc_build",
		Description: "Детерминированная проверка совместимости подобранных компонентов ПК " +
			"(сокеты, тип памяти, мощность БП, длины и форм-факторы).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in buildInput) (*mcp.CallToolResult, any, error) {
		digest := toolbox.ValidateBuild(ctx, in.CPU, in.Motherboard, in.RAM, in.GPU, in.PSU, in.SSD, in.Case)
		return textResult(digest), nil, nil
	})

	return server.Run(context.Background(), &mcp.StdioTransport{})
}

func textResult(digest string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: digest}},
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

