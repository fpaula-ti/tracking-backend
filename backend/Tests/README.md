# Testes do backend

Estrutura de destino da migração:

```text
Tests/
  UnitTests/
  IntegrationTests/
  E2ETests/
  Fixtures/
```

Os testes Go atuais são gradualmente convertidos para testes externos de pacote
(`package x_test`) antes de serem movidos para esta árvore. Isso é necessário
para preservar a compilação: um ficheiro Go noutra pasta não pertence ao pacote
de produção e não tem acesso aos seus símbolos privados.

Enquanto a migração estiver em curso, execute a baseline legada com `go test
./...` e os testes de integração com `go test -tags integration ./...`.
