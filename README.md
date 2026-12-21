# onebus

CLI/TUI minimalista em Go para consultar e acompanhar rotas de ônibus em tempo real (foco inicial em **Belo Horizonte** e **Contagem / RMBH**). Pensada para rodar em servidor **Ubuntu** acessado via **SSH pelo Termux**, com baixo uso de memória/CPU e saída compacta para terminais estreitos.

## Estrutura

```text
onebus/
├── cmd/onebus/main.go             # Ponto de entrada CLI, flags e seleção de provedor
├── internal/
│   ├── location/
│   │   ├── location.go            # Resolver (flag > env > arquivo > último salvo > fallback)
│   │   └── location_test.go
│   ├── providers/
│   │   ├── provider.go            # Interface TransitProvider e tipos/formatadores comuns
│   │   ├── mock.go                # MockProvider realista (BH / Contagem / Confins)
│   │   ├── mock_test.go
│   │   ├── pbh.go                 # Stub + TODOs: PBH/SUMOB (GTFS + GTFS-RT)
│   │   ├── transcon.go            # Stub + TODOs: TransCon Contagem (GTFS estático)
│   │   └── otimo.go               # Stub + TODOs: ÓTIMO / DER-MG + Nominatim/OSM
│   └── ui/
│       ├── model.go               # Estado e navegação das 3 telas (Bubble Tea)
│       ├── view.go                # Renderização compacta e responsiva
│       ├── styles.go              # Estilos minimalistas sem poluição visual
│       └── model_test.go
├── go.mod
└── README.md
```

## Build e execução no Ubuntu (SSH / Termux)

```bash
go build -o onebus ./cmd/onebus
./onebus
```

Para instalar no `$PATH` do usuário:

```bash
go build -o ~/.local/bin/onebus ./cmd/onebus
onebus
```

## Localização atual em tempo real

A prioridade de resolução é:

1. **Flags CLI**: `./onebus --lat -19.9389 --lon -43.9371 --label "Savassi"`
2. **Variáveis de ambiente**:
   ```bash
   ONEBUS_LAT=-19.9443 ONEBUS_LON=-44.0398 ONEBUS_LABEL="Eldorado" ./onebus
   ```
3. **Arquivo local** (`--location-file` ou `ONEBUS_LOCATION_FILE`, padrão `~/.config/onebus/location.json`). Aceita JSON ou texto simples:
   ```json
   {"lat": -19.9191, "lon": -43.9386, "label": "Praça Sete"}
   ```
   ou:
   ```text
   -19.9191,-43.9386|Praça Sete
   ```
4. **Último local salvo** em `~/.config/onebus/last_location.json`.
5. **Fallback** padrão (Praça Sete, BH).

Para testar apenas a resolução de localização:

```bash
./onebus --check-location
```

## Navegação rápida

- **Tela 1 — Menu Principal**: `1`, `2`, `j`/`k` ou `↑`/`↓` + `Enter` (`q`/`Esc` sai).
- **Tela 2 — Pedir ônibus**: digite o destino + `Enter` (fuzzy match). Na lista de rotas: `1`–`9`, `j`/`k` ou setas + `Enter`, `e` edita o destino, `Esc` volta.
- **Tela 2b — Agendar ônibus**: origem (`Enter` vazio usa o local atual) → destino → data/hora (`14:30`, `21/12 14:30`, `amanha 07:30`) → seleção de rota.
- **Tela 3 — Focused View**: contagem regressiva em tempo real, ponto/endereço/referência e linha(s). Atalhos: `r` atualizar, `b`/`Esc` voltar, `m` menu, `q` sair.

## Próximos passos (adapters reais)

Cada provedor implementa `providers.TransitProvider` e pode ser selecionado via `--provider`:

- `pbh` (`internal/providers/pbh.go`): carregar GTFS estático da PBH/SUMOB (`ONEBUS_PBH_GTFS`) e consultar GTFS-RT (`ONEBUS_PBH_GTFSRT_URL`) com cache curto.
- `transcon` (`internal/providers/transcon.go`): indexar `stops.txt` / `stop_times.txt` da TransCon (`ONEBUS_TRANSCON_GTFS`).
- `otimo` (`internal/providers/otimo.go`): adapter/scraper para linhas metropolitanas (`ONEBUS_OTIMO_URL`) e geocodificação Nominatim/OSM (`ONEBUS_NOMINATIM_URL`).
