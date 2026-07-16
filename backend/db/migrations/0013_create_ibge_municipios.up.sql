-- Reference data: Brazilian municipalities (IBGE code). Seeded in 0014.

CREATE TABLE ibge_municipios (
    codigo_ibge INTEGER     PRIMARY KEY,
    uf          CHAR(2)     NOT NULL,
    nome        VARCHAR(200) NOT NULL
);

CREATE INDEX idx_ibge_municipios_uf_nome ON ibge_municipios (uf, nome);
