package application

import (
	"context"
)

// RegenerateRouteGenerationUseCase creates a fresh execution (same rules as generate).
type RegenerateRouteGenerationUseCase struct {
	inner *GenerateRoutesUseCase
}

func NewRegenerateRouteGenerationUseCase(inner *GenerateRoutesUseCase) *RegenerateRouteGenerationUseCase {
	return &RegenerateRouteGenerationUseCase{inner: inner}
}

func (uc *RegenerateRouteGenerationUseCase) Execute(ctx context.Context, in GenerateRoutesInput) (GenerateRoutesOutput, error) {
	return uc.inner.Execute(ctx, in)
}
