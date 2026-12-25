# Cache, Deploy e Central de Operações (`OperationsHub`)

Este documento registra as decisões de arquitetura aplicadas para eliminar regressões de cache no navegador (`F5` carregando versões antigas) e estabilizar a **Central de Operações & Margem** (`/`) no frontend e backend do Radare.

---

## 1. Política de Cache e Deploy do Webapp

### Problema anterior
O projeto utilizava `vite-plugin-pwa` (`Workbox`) em `apps/webapp/vite.config.ts`. O Service Worker gerado (`sw.js`) fazia *precache* do `index.html` e dos bundles JS/CSS, servindo versões antigas do app no `F5` tanto em produção quanto em ambiente local (`http://localhost:5173`) quando havia um Service Worker registrado anteriormente. Além disso, `apps/webapp/nginx.conf` não definia cabeçalhos `Cache-Control` explícitos.

### Solução aplicada
1. **Remoção do `VitePWA` (`apps/webapp/vite.config.ts`)**
   - Uma consola operacional industrial em tempo real não deve servir *app shells* antigos a partir de Service Worker.
   - O build (`npm run build`) agora gera apenas `index.html`, `sw.js` (kill-switch) e `assets/` com hash de conteúdo.
2. **Kill-switch para clientes com Service Worker antigo**
   - `apps/webapp/public/sw.js`: ao ser instalado/ativado, limpa todos os caches do `CacheStorage`, executa `self.registration.unregister()` e recarrega as abas abertas.
   - `apps/webapp/src/main.tsx`: no boot da aplicação, verifica `navigator.serviceWorker.getRegistrations()`, remove qualquer registro legado, apaga `caches` antigos e força um reload único (protegido por `sessionStorage.getItem('radare_sw_purged')`) se havia um controller ativo.
3. **Cabeçalhos HTTP no Nginx (`apps/webapp/nginx.conf`)**
   - `/` (`index.html`) e `= /sw.js`: `Cache-Control: no-store, no-cache, must-revalidate` — garante que todo `F5` após deploy receba o `index.html` novo.
   - `/assets/`: `Cache-Control: public, max-age=31536000, immutable` — seguro porque os arquivos gerados pelo Vite possuem hash no nome.

> **Nota para quem já tinha `sw.js` preso no navegador:** execute um *hard reload* (`Ctrl + Shift + R`) uma única vez (ou remova o Service Worker em DevTools → *Application / Storage* → *Service Workers* → *Unregister*).

---

## 2. Central de Operações & Margem (`OperationsHub`)

Arquivo principal: `apps/webapp/src/routes/app/dashboard/OperationsHub.tsx` (carregado diretamente na rota `/` em `apps/webapp/src/routes/app/index.tsx`, sem `lazyRouteComponent`, para evitar flash de carregamento no reload).

### Estado e Cache de Dados (`@tanstack/react-query`)
- As chamadas operacionais rodam via `useQuery` (`queryKey: ['operations-hub', activeAreaId ?? 'global', streamNames, measured, reconciled]`) com `staleTime: 30_000` e `placeholderData: keepPreviousData`.
- Erros de API são exibidos em banner explícito na tela (não são mais silenciados com `.catch(() => {})`).
- A barra `AreaHierarchyBar` (`FERM`, `DEST`, `UTIL` ou planta global) filtra as correntes e previsões de deriva exibidas nos painéis.

### Contratos de API (Frontend ↔ Backend Go)

| Endpoint | Formato de JSON esperado / retornado | Observações |
| --- | --- | --- |
| `POST /api/financial/impact` | **camelCase**: entrada `streams` (`tag`, `unitPrice`, `isProduct`, `isFeed`, `isUtility`), `measured`, `reconciled`, `outlierIdx`, `hoursPerMonth`; saída `unexplainedLossPerHour`, `unexplainedLossPerMonth`, `outlierRiskPerMonth`, `totalProductValuePerHour`, `topRiskTag`. | Definido em `apps/backend/internal/handlers/financial_handlers.go` e `apps/backend/internal/reconciliation/financial.go`. |
| `POST /api/drift/analyze` | **snake_case** com matriz `tags × tempo`: `tags` (`N`), `history` (`N` séries temporais, uma por tag), `tolerances` (`N`), `interval_hours`. | `AnalyzePlantDrift` exige `len(tags) == len(history) == len(tolerances)`. |
| `POST /api/efficiency/kpis` | `streams`, `config` (`feed_tags`, `product_tags`, `steam_tags`, `water_tags`) e `shifts`. | Retorna rendimento, vapor específico, razão de água e comparativo por turno. |

---

## 3. Execução Local e Validação

### Ambiente local
- **Banco principal (`radare-database-local`)**: `127.0.0.1:5432`
- **Banco de logs (`radare-logdb-local`)**: `127.0.0.1:5433`
- **Backend Go (`http://localhost:8080`)**:
  ```bash
  cd apps/backend
  LOG_DB_URL="postgresql://radare:radare@127.0.0.1:5433/radare_logs?sslmode=disable" go run ./cmd/api
  ```
- **Frontend Vite (`http://localhost:5173`)**:
  ```bash
  cd apps/webapp
  npm run dev
  ```

### Comandos de verificação
- Frontend: `cd apps/webapp && npx vitest run src/routes/app/index/ && npm run build`
- Backend: `cd apps/backend && go test -count=1 ./internal/handlers/...`
