package domain

// ActorRoleConsolidationWorker is used for worker-emitted consolidation events (no JWT).
// RN-20.2 platform-only nullable tenant_id uses platform%; worker events always set tenant_id.
const ActorRoleConsolidationWorker = "consolidation_worker"

// ActorRoleSimulationWorker is used for scheduled simulation implementation (no JWT).
const ActorRoleSimulationWorker = "simulation_worker"
