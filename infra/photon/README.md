# Photon privado

O Compose executa Photon somente com um JAR e índice locais. Eles não pertencem
ao Git. Baixe uma release do Photon e um dump compatível, confira os checksums
e coloque-os em `infra/photon/runtime/photon.jar` e `infra/photon/data/`.

Use `docker compose --profile geocoding up -d photon`. O serviço escuta apenas
em `127.0.0.1:2322` no desenvolvimento; em produção não publique essa porta.

O primeiro índice deve cobrir Amazonas/Manaus. A URL da API nunca é entregue ao
browser: o backend expõe apenas `/api/v1/geocoding/search` e `/reverse`.
