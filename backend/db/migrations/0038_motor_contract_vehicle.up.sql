-- M08 motor automático: contrato fechado (M03) + categoria de veículo (M05).

ALTER TABLE revenue_contracts
    ADD COLUMN IF NOT EXISTS contracted_route_count INTEGER
        CHECK (contracted_route_count IS NULL OR contracted_route_count >= 1),
    ADD COLUMN IF NOT EXISTS allowed_vehicle_categories TEXT[];

COMMENT ON COLUMN revenue_contracts.contracted_route_count IS
    'Pacote closed_contract: número fixo de rotas (RN-08.30). NULL fora de closed_contract.';
COMMENT ON COLUMN revenue_contracts.allowed_vehicle_categories IS
    'Frota permitida no contrato (ex.: onibus, micro_onibus). NULL = sem restrição.';

ALTER TABLE vehicles
    ADD COLUMN IF NOT EXISTS vehicle_category VARCHAR(30)
        CHECK (vehicle_category IS NULL OR vehicle_category IN (
            'van', 'micro_onibus', 'onibus', 'car'
        ));

COMMENT ON COLUMN vehicles.vehicle_category IS 'Categoria para validação RN-08.33 no motor automático.';
