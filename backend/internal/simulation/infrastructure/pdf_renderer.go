package infrastructure

import (
	"bytes"
	"context"
	"fmt"

	"github.com/go-pdf/fpdf"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// ProposalPDFRenderer renders internal and factory PDF variants (RN-14.13).
type ProposalPDFRenderer struct{}

func NewProposalPDFRenderer() *ProposalPDFRenderer {
	return &ProposalPDFRenderer{}
}

func (p *ProposalPDFRenderer) RenderInternal(_ context.Context, sim domain.RouteSimulation, res domain.SimulationResult) ([]byte, error) {
	return renderPDF(sim, res, true)
}

func (p *ProposalPDFRenderer) RenderFactory(_ context.Context, sim domain.RouteSimulation, res domain.SimulationResult) ([]byte, error) {
	return renderPDF(sim, res, false)
}

func renderPDF(sim domain.RouteSimulation, res domain.SimulationResult, includeEconomics bool) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetAutoPageBreak(true, 15)
	pdf.AddPage()
	pdf.SetFont("Arial", "B", 14)
	title := "Proposta de simulação — fábrica"
	if includeEconomics {
		title = "Proposta de simulação — interno"
	}
	pdf.CellFormat(0, 10, title, "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 11)
	pdf.CellFormat(0, 8, fmt.Sprintf("Simulação: %s", sim.Name), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 8, fmt.Sprintf("Tipo: %s", sim.SimulationType), "", 1, "L", false, 0, "")
	pdf.Ln(4)
	if includeEconomics {
		if res.KmBefore != nil && res.KmAfter != nil {
			deltaKm := *res.KmBefore - *res.KmAfter
			pdf.CellFormat(0, 7, fmt.Sprintf("Km antes: %.2f | Km depois: %.2f | Δkm: %.2f", *res.KmBefore, *res.KmAfter, deltaKm), "", 1, "L", false, 0, "")
		}
		if res.EstimatedLitersSaved != nil {
			pdf.CellFormat(0, 7, fmt.Sprintf("Litros estimados economizados: %.2f L", *res.EstimatedLitersSaved), "", 1, "L", false, 0, "")
		}
		if res.EstimatedLitersBefore != nil && res.EstimatedLitersAfter != nil {
			pdf.CellFormat(0, 7, fmt.Sprintf("Litros antes: %.2f | Litros depois: %.2f", *res.EstimatedLitersBefore, *res.EstimatedLitersAfter), "", 1, "L", false, 0, "")
		}
		if res.ConfidenceIntervalPct != nil {
			pdf.CellFormat(0, 7, fmt.Sprintf("Intervalo de confiança: ±%.0f%%", *res.ConfidenceIntervalPct), "", 1, "L", false, 0, "")
		}
	}
	pdf.Ln(4)
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(0, 8, "Rotas propostas", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 10)
	for i, route := range res.ProposedRoutes.Routes {
		pdf.CellFormat(0, 6, fmt.Sprintf("%d) %.2f km — %d paradas", i+1, route.Km, len(route.Stops)), "", 1, "L", false, 0, "")
	}
	pdf.Ln(4)
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(0, 8, "Avisos", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	for _, d := range res.Disclaimers {
		pdf.MultiCell(0, 5, "- "+d, "", "L", false)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
