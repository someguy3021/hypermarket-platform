// Package grpcapi is the inventory primary adapter: hm.inventory.v1 over
// gRPC. Domain outcomes (insufficient stock) travel in the response; only
// malformed input and infrastructure failures become gRPC errors.
package grpcapi

import (
	"context"
	"log/slog"

	inventoryv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/inventory/v1"
	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/domain/stock"
	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/usecase/reservation"
)

// Server implements inventoryv1.InventoryServiceServer.
type Server struct {
	inventoryv1.UnimplementedInventoryServiceServer
	svc *reservation.Service
	log *slog.Logger
}

func NewServer(svc *reservation.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) ReserveItems(ctx context.Context, req *inventoryv1.ReserveItemsRequest) (*inventoryv1.ReserveItemsResponse, error) {
	items := make([]stock.ItemQuantity, 0, len(req.GetItems()))
	for _, it := range req.GetItems() {
		items = append(items, stock.ItemQuantity{SKU: it.GetSku(), Quantity: it.GetQuantity()})
	}
	res, err := s.svc.Reserve(ctx, reservation.ReserveCmd{
		OrderID: req.GetOrderId(),
		Items:   items,
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	resp := &inventoryv1.ReserveItemsResponse{ReservationId: res.ReservationID}
	for _, ins := range res.Insufficient {
		resp.Insufficient = append(resp.Insufficient, &inventoryv1.InsufficientItem{
			Sku:       ins.SKU,
			Requested: ins.Requested,
			Available: ins.Available,
		})
	}
	return resp, nil
}

func (s *Server) ReleaseItems(ctx context.Context, req *inventoryv1.ReleaseItemsRequest) (*inventoryv1.ReleaseItemsResponse, error) {
	released, err := s.svc.Release(ctx, req.GetOrderId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &inventoryv1.ReleaseItemsResponse{Released: released}, nil
}

func (s *Server) GetStock(ctx context.Context, req *inventoryv1.GetStockRequest) (*inventoryv1.GetStockResponse, error) {
	view, known, err := s.svc.Stock(ctx, req.GetSku())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	if !known {
		return &inventoryv1.GetStockResponse{}, nil
	}
	return &inventoryv1.GetStockResponse{Stock: &inventoryv1.Stock{
		Sku:       view.SKU,
		Available: view.Available,
		Reserved:  view.Reserved,
	}}, nil
}

func (s *Server) SetStock(ctx context.Context, req *inventoryv1.SetStockRequest) (*inventoryv1.SetStockResponse, error) {
	if err := s.svc.Upsert(ctx, req.GetSku(), req.GetAvailable()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &inventoryv1.SetStockResponse{}, nil
}
