-- Política: a partir daqui (ficheiros 0023 em diante) use apenas migrações **incrementais** (ALTER, CREATE IF NOT EXISTS,
-- dados com ON CONFLICT, etc.) que não dependam de TRUNCATE global.
--
-- A migração 0021 é o “reset + volume fake” para ambiente de desenvolvimento; não a inclua no bundle
-- de produção quando consolidar migrações por feature.
SELECT 1;
