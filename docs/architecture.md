# Arquitectura inicial

Estado: H0, H0.5 y H1–H4 implementados y mergeados; aceptación manual OK confirmada por el responsable el 2026-12-13. H5–H11 tienen implementación y validaciones pendientes según el [roadmap](roadmap.md). H12–H14 describen el diseño objetivo. [Registro de aceptación](quality.md#registro-de-aceptación-h0h4). [BYO Coding Agent](https://www.byoharness.dev/) sirve como referencia educativa.

## Stack
| Área | Selección |
|---|---|
| Core | Go, context.Context, goroutines, channels, standard library |
| CLI | Cobra |
| TUI | Bubble Tea, Bubbles, Lip Gloss |
| Modelos | OpenAI Go SDK / transporte oficial según auth; Anthropic Messages HTTP/SSE; Ollama HTTP/NDJSON |
| Motores externos | SDK oficial de Copilot y adaptadores explícitos, opcionales |
| Auth | API keys, OAuth 2.0/PKCE cuando corresponda, keyring OS |
| Persistencia | SQLite propia de YG2 con `database/sql`, `modernc.org/sqlite` y migraciones versionadas |
| MCP | SDK oficial Go v1.8.0 por stdio para H9, cliente dedicado para YTK |
| Memoria | Your Team Knowledge (YTK), mediante contrato desacoplado |
| Telemetría | Eventos JSON locales en SQLite, informes por tarea y exportación explícita |
| Calidad y release | Go testing, GitHub Actions, GoReleaser |

Go y el motor propio son decisiones aceptadas; las librerías concretas son propuestas sujetas a compatibilidad, licencias y pruebas. Fijar versiones reproducibles al implementar.

## Componentes

```mermaid
flowchart TD
  UI[CLI / TUI] --> APP[Application / session commands]
  APP --> AG[Agent runtime]
  AG --> CTX[Context manager]
  AG --> PROV[Model provider]
  PROV --> AUTH[Auth profiles / credential store]
  AG --> TOOLS[Tool registry / executor]
  TOOLS --> PERM[Permission gate]
  PERM --> WS[Workspace / shell / MCP]
  AG --> SESS[Session store]
  CTX --> MEM[Optional memory connector / YTK]
  AG --> EVT[Events / observability]
  EVT --> UI
  APP --> EXT[Optional external engine adapters]
```

- UI: envía comandos y renderiza eventos; no conoce secretos ni protocolos de modelo.
- Runtime: controla turnos, streaming, tool calls, cancelación, presupuestos y terminación.
- Provider: normaliza mensajes, llamadas a herramientas, uso y capacidades; no ejecuta herramientas.
- Auth: resuelve un perfil explícito, entrega credenciales al transporte y gestiona expiración.
- Tools: esquema, validación, autorización previa, ejecución y resultados acotados.
- Context: presupuesto, instrucciones del proyecto y compactación preservando pares tool call/result.
- Sessions: SQLite propia, historial, checkpoints, estados e identidad de proveedor/modelo; no depende de YTK.
- Memory: recuperación/guardado opcionales; YTK independiente, sin acceso directo a su DB.
- MCP: descubrimiento, configuración y ejecución bajo la misma política de permisos.
- External engines: contrato distinto del proveedor de inferencia; capabilities y control propios.
- Events: metadatos estructurados, métricas y proyección de estado para UI.

## Ciclo agéntico

1. Recibir input y resolver sesión, perfil, capacidades y presupuesto.
2. Preparar contexto y enviar petición cancelable al proveedor.
3. Consumir stream; acumular texto y tool calls completos y válidos.
4. Si hay tool calls, verificar esquema, límites y permisos; ejecutar solo autorizadas.
5. Agregar resultados correlacionados por ID, persistir checkpoint y repetir.
6. Terminar por respuesta final, cancelación, límite, error o solicitud de intervención. Publicar estado y uso real o desconocido.

No repetir efectos de escritura/shell automáticamente tras un resultado ambiguo. Distinguir reintento de transporte de recuperación de tarea.

## Contratos conceptuales (no API definitiva)

- ModelProvider: Stream(ctx, request) -> eventos / error; Capabilities y catálogo de modelos.
- AuthProfile / CredentialStore: Resolve, Refresh, Revoke/Forget; alcance por cuenta y modalidad.
- Tool: Spec, Validate, Execute(ctx, input); PermissionPolicy: Decide.
- SessionStore: Append, Load, Checkpoint; MemoryConnector: Retrieve, Save, Health.
- EventSink: Publish; ExternalEngine: Run/Cancel con capabilities declaradas.

Eventos mínimos: turn.started, model.delta, tool.requested, tool.approval, tool.completed, usage.updated, turn.completed/failed/cancelled. IDs correlacionados, orden por sesión, sin secretos. Las interfaces se introducen cuando existe un consumidor real.

H1.A introduce `internal/agent` como contrato interno. La TUI consume sus eventos de turno para la conversación de texto. Cada evento lleva un ID de turno único dentro del proceso y una secuencia dentro del turno. Un fallo o una cancelación no incorpora el turno parcial al contexto del proveedor. El historial estructurado valida que cada resultado de herramienta se refiera a una llamada pendiente y que cada llamada obtenga un solo resultado. H1.B–C incorporan streaming de herramientas, registro explícito y validación de la tanda completa antes de ejecutar. La TUI adopta el historial estructurado solo al completar el turno. El proveedor normaliza llamadas completas de Responses y serializa resultados por ID.

## Layout objetivo
```text
cmd/gear/main.go
internal/{agent,auth,provider,adapter,tools,permissions,context,session,memory,mcp,config,telemetry,tui}/
docs/
tests/
.github/
go.mod
go.sum
```
Crear paquetes de forma incremental, no scaffolding vacío. Evitar dependencias cíclicas: runtime depende de contratos, adaptadores de infraestructura los implementan, composición en cmd. La TUI nunca llama al proveedor directamente.

## H1: límites

Cuatro rondas, cuatro llamadas, cinco minutos, 256 KiB de texto y 100.000 tokens reportados por turno. El límite de tokens se evalúa con uso real después de cada solicitud y no garantiza un tope de facturación; el uso incompleto no se presenta como total conocido. El único ejecutor de H1 es `gear_test`, sin efectos externos y habilitado con `/test-tool`. H2 introduce permisos y herramientas reales. Los modelos que requieren elementos de razonamiento opacos entre llamadas necesitan validación adicional del transporte.

## H2: herramientas y política de permisos

`internal/tools` implementa un registry por workspace explícito. `internal/agent` consume sus contratos sin conocer filesystem ni terminal. Las operaciones de lectura son automáticas dentro de la raíz habilitada; las de mutación y shell pasan por `PreparedTool`, `tool.approval` y una decisión de usuario de un solo uso, ligada al preview. La TUI no puede aprobar desde texto del modelo. El transportador recibe únicamente esquemas y resultados correlacionados. `os.Root` restringe los accesos directos de archivos; shell no es aislamiento del SO. Ver [alcance y límites](tools-security.md).

## Contexto operativo del host (H2.C)

`internal/tools.EnvironmentContext` construye instrucciones acotadas en cada turno de workspace. Incluye GOOS, GOARCH, raíz lógica de trabajo, convenciones de rutas, permisos, límites de comandos, sintaxis y candidatos detectados mediante `exec.LookPath` solo si shell está habilitado. No ejecuta programas ni incluye PATH, valores de entorno, rutas absolutas, identidad del host o credenciales. El motor antepone una instrucción `developer` transitoria en cada ronda mediante `StartLoopWithContext`; no forma parte del historial confirmado y no puede recibirse como rol durable. Se reconstruye al siguiente turno y no sustituye el gate de permisos. La TUI y `/test-tool` sin herramientas de workspace conservan su flujo anterior.

## H3 / H8: dos dominios de persistencia

YG2 posee `SessionStore` y su SQLite operacional; YTK posee su SQLite/FTS5 de memorias seleccionadas. No hay tablas compartidas, acceso SQL cruzado ni dependencia obligatoria. H3 incorpora almacenamiento, historial y recuperación sin instalar YTK; H8 incorpora el conector opcional y referencias de sesión de memoria, sin trasladar transcripts a YTK. Ver [ADR 0002](decisions/0002-session-persistence.md).

El paquete `internal/memory` implementa `MemoryConnector` mediante la CLI standalone de YTK y un cliente MCP por stdio limitado a búsqueda, inicio, guardado y cierre. La TUI administra instalación, consentimiento y configuración. El loop recibe una función opcional de recuperación por turno, sin importar el adaptador. Calcula el presupuesto con la representación completa y descarta primero las notas opcionales. El journal recibe un aviso de estado sin el contenido recuperado. Ver [contrato y límites de H8](memory.md).

## H3: implementación operacional

`internal/session` implementa `SessionStore` con SQLite (WAL, synchronous FULL, migración v1 y lock de proceso). Cada turno se registra antes de invocar al proveedor; el runtime usa `Recorder` sin depender de SQLite. Las decisiones de aprobación y la intención de ejecutar se confirman antes del efecto externo. Solo un `turn.completed` confirmado reemplaza historial; fallos o interrupciones conservan la evidencia del turno y exigen revisión. La TUI restaura el último historial completo y no reejecuta herramientas ni recupera autorizaciones. Ver [sesiones](sessions.md).

El cierre del runtime usa `agent.Completion` como señal independiente de la entrega de eventos. La composición TUI cancela y espera hasta 10 s antes de cerrar SQLite y su lock, incluso si la UI ya terminó. El contexto de persistencia final no hereda la cancelación del turno; el fallo se informa y la recuperación posterior conserva checkpoints confirmados.

Recovery Center consume `PendingCount`, `List`, `Recovery` y `Archive` del SessionStore. `RecoveryContext` reconstruye la cadena incompleta acotada del journal; `recovering` conserva la revisión entre arranques. Datos históricos se adjuntan como JSON al mensaje de usuario únicamente al continuar; la política developer es estática. El historial parcial no se transforma en llamadas ejecutables. Archivo reversible conserva evidencia.

## H4: contexto

La preparación por turno incorpora instrucciones de proyecto con alcance explícito, presupuesto local aproximado, compactación de turnos confirmados y extractos durables en SQLite. El historial original se conserva. El uso de caché reportado por el proveedor se muestra separado de las estimaciones locales. Ver [evidencia H4](roadmap.md#evidencia-h4).

## H5.A: proveedores nativos

`internal/provider/native.go` adapta ambos protocolos al contrato existente de streaming y tools. La selección se realiza por proveedor/modalidad del perfil en `cmd/gear`; no modifica el runtime ni el almacenamiento. Se reutiliza el keyring mediante referencias aleatorias de perfil, Ollama nunca consulta credenciales y la identidad visible incorpora proveedor/modelo. Se eligió HTTP estándar para evitar una nueva dependencia y mantener control del transporte. La preservación de bloques de razonamiento opacos queda fuera del contrato inicial.

## H5.B–C: transportes y runtime opcional

ChatAPI en internal/provider/chat_api.go reutiliza el contrato Streamer/StreamTools y la prueba inocua de herramientas; adapta Chat Completions SSE para Gemini y OpenRouter. Las sesiones y aprobaciones permanecen en el core. La decisión de no preservar estado opaco evita ejecutar llamadas que no podrían reanudarse fielmente. El SDK de Copilot es un runtime agéntico, no un cliente de inferencia equivalente: se aísla en experiments/copilot-sdk con módulo propio y smoke fijo. No se incorpora al binario principal, no hereda permisos ni se conecta a SQLite de Gear. Integración productiva posterior requiere contrato explícito de runtime externo, cancelación, uso y checkpoints.

## H9 · Extensiones

`internal/extensions` lee las definiciones del usuario y expone cada herramienta MCP seleccionada como `agent.RegisteredTool`. La TUI decide si corresponde agregarla al registro de ese turno. El loop valida el lote, pide aprobación, registra la decisión y, cuando hay persistencia, guarda la intención antes del efecto. El adaptador comprueba de nuevo el catálogo y llama al servidor una sola vez. Los resultados conservan el ID de la llamada.

Una skill aporta texto al contexto opcional de usuario. El motor conserva el prompt original en SQLite y calcula el tamaño de la solicitud con la guía y la memoria antes de enviarla. Se priorizan los mensajes e instrucciones obligatorios, después la skill seleccionada y finalmente las notas de YTK. La [guía de extensiones](extensions.md) documenta los límites y el ciclo de vida.

## H10 · Delegación

`agent.StartDelegation` abre un turno padre con el mismo mecanismo de eventos, checkpoints y cierre que el chat. Cada hijo ejecuta un ciclo independiente del mismo proveedor. Solo el coordinador envía eventos al journal del padre. La clave durable del turno agrupa los ID de los hijos y sus roles. Los eventos agregan metadatos opcionales al JSON existente de SQLite.

El coordinador reserva cuotas iguales, propaga el plazo del padre y espera a todos los ciclos antes de completar el turno. Se publica una única respuesta cuando terminan todos los roles. Ver [contratos de uso y límites](subagents.md).

## H11 · Observabilidad

El runtime emite `model.requested` y `model.completed` por ronda. La TUI asocia el proveedor, el modelo y la etapa al journal antes de iniciar el turno. `internal/telemetry` proyecta una lista cerrada de campos y guarda el evento junto al checkpoint en una única transacción. Los deltas siguientes al primero conservan su registro operativo sin otro evento de métricas.

`Store.Metrics` filtra por sesión e identidad. La consulta lee las métricas y el estado del turno sin acceder al cuerpo de la conversación. Los informes agrupan etapas por tarea antes de renderizar o exportar. La [guía de observabilidad](observability.md) describe la cobertura y el formato.
