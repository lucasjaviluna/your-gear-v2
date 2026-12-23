# Your Gear V2

> Harness agéntico local, extensible y seguro, escrito en Go.

**Estado actual** · H0–H4 cuentan con [aceptación manual](docs/quality.md#registro-de-aceptación-h0h4). H5.A–B y el diagnóstico experimental de Copilot están integrados, con pruebas reales pendientes. La [clasificación de tareas](docs/classification.md) y la [planificación SDD](docs/planning.md) se integraron en los PR [#16](https://github.com/lucasjaviluna/your-gear-v2/pull/16) y [#17](https://github.com/lucasjaviluna/your-gear-v2/pull/17). Quedan pendientes la aceptación interactiva y las mediciones con modelos reales. H8 incorpora [memoria opcional con YTK](docs/memory.md). H9 agrega [servidores MCP y skills](docs/extensions.md). H10 incorpora [subagentes de solo lectura](docs/subagents.md). H11 permite consultar [métricas y trazas locales](docs/observability.md).

Your Gear V2 busca ofrecer a desarrolladores una experiencia de coding agent fluida, con control sobre modelos, herramientas, permisos, contexto, memoria y consumo. El motor agéntico será propio; Pi, Node.js y otros harness no serán dependencias obligatorias.

## Instalar una versión

Descargá el paquete para tu sistema desde [Releases](https://github.com/lucasjaviluna/your-gear-v2/releases), verificá su procedencia e instalá el ejecutable en tu PATH. Consultá la [guía de instalación, actualización y rollback](docs/distribution.md).

## Medir una tarea

Usá `/metrics` para consultar tiempos, tokens, herramientas y resultados de la sesión. Con `/metrics trace` podés seguir la última tarea, incluidas las etapas de SDD o los subagentes. `/metrics export` muestra qué incluiría el JSON local y `/metrics export confirm` lo crea. Ver [cobertura y privacidad](docs/observability.md).

## Delegar una tarea

Con el workspace habilitado, probá `/delegate both Evaluá el manejo de errores en internal/agent`. El planificador y el revisor trabajan en paralelo con el modelo actual. Para pedir un único informe, reemplazá `both` por `planner` o `reviewer`. Usá **Esc** para cancelar el grupo y `/session` para consultar el último turno. Ver [presupuesto, aislamiento y prueba local](docs/subagents.md).

## Extender Gear

Con el workspace habilitado, usá `/mcp list` para consultar los servidores locales y `/skills list` para ver guías de proyecto y usuario. Revisá cada activación con **Ctrl+Y** o cancelá con **Esc**. Cada llamada MCP espera una aprobación individual.

Probá la [guía con servidor local y simulador](docs/extensions.md#prueba-con-el-simulador) o revisá la skill de este repositorio con `/skills show project/revision-go`.

## Recordar decisiones del proyecto

Abrí `/workspace RUTA` y escribí `/memory`. Si ya tenés YTK 0.1.14 en el PATH, usá `/memory on`. Para descargar la versión firmada desde Gear, usá `/memory install` y después `/memory on`. Revisá cada propuesta y confirmá con **Ctrl+Y** o cancelá con **Esc**.

Después del primer turno, probá `/memory save decision Importes | Guardar el dinero en centavos` y `/memory search centavos`. Con la memoria activa, el modelo del perfil puede recibir notas del proyecto. `/memory off` detiene las consultas y conserva los datos. Consultá [instalación, permisos y pruebas](docs/memory.md).

## Planificar un cambio

Con el workspace activo, usá `/plan TAREA` para generar una especificación. Editá con **E**, guardá con **Ctrl+S** y aprobá con **Ctrl+Y**. Después de implementar, usá `/plan verify`. Para una tarea directa usá `/direct TAREA`. Ver [planes, permisos y comparación de modalidades](docs/planning.md).

## Clasificar una tarea antes de enviarla

Usá `/classify TAREA` para ver la clase, la complejidad y la ruta sugerida. Podés corregir la propuesta y confirmar con Ctrl+Y o volver a editar con Esc. `/classify on` activa una consulta adicional por tarea en este chat y `/classify off` la desactiva. Con un modelo real puede consumir cuota. Ver [rutas, permisos y evaluación de H6](docs/classification.md).

## Probar con el proveedor simulado

Con Go 1.26.4 o superior, ejecutá `go run ./cmd/gear` desde una terminal interactiva. Para usar el comando `gear` de los ejemplos siguientes, instalalo con `go install ./cmd/gear` y agregá el directorio de binarios de Go al PATH.

En la pantalla inicial, usá las flechas y **Enter** para elegir el simulador o un perfil. También podés crear perfiles, guardar una API key o usarla de forma efímera, conectar ChatGPT en el navegador, elegir un modelo y consultar el diagnóstico. **Esc** vuelve o cancela una operación. En la conversación, **Ctrl+B** cierra el chat en memoria y vuelve a perfiles.

- Escribí un mensaje y presioná **Enter**. La respuesta simulada aparece por fragmentos.
- Usá **Alt+Enter** o **Ctrl+J** para insertar una línea, y **Ctrl+P/N** para recorrer los mensajes enviados.
- Presioná **Esc** mientras se genera para cancelar. Después podés enviar otro mensaje.
- Si una respuesta falla, **Ctrl+R** reintenta el mensaje explícitamente.
- Usá **Re Pág** y **Av Pág** para recorrer el historial. Salí con **Ctrl+C**.

El proveedor simulado funciona sin credenciales y sin llamadas de red. El historial de conversación se guarda en SQLite local (H3). Para consultar la ayuda sin abrir la TUI, usá `go run ./cmd/gear --help`.

Si Git Bash con mintty muestra «requiere una terminal interactiva», compilá el binario y ejecutalo con `winpty`:

```bash
go build -o gear.exe ./cmd/gear
winpty ./gear.exe
```

Podés agregar los mismos argumentos de perfil, modelo o login al comando `winpty ./gear.exe`.

## Usar OpenAI con API key

1. Creá un perfil con `gear profiles add trabajo --model MODELO`, reemplazando `MODELO` por un identificador habilitado para Responses en tu proyecto de OpenAI.
2. Ejecutá `gear login --profile trabajo` e ingresá la API key en el campo oculto. OpenAI verifica que la clave pueda consultar el modelo antes de guardarla en el keyring.
3. Ejecutá `gear --profile trabajo` y enviá un mensaje. La TUI muestra el perfil, la modalidad, el modelo y los tokens que OpenAI informa. La conversación usa la facturación por API de ese proyecto.

Usá `gear profiles list` para ver los perfiles. Cada perfil tiene un modelo fijo. Para elegir otro, creá y seleccioná otro perfil explícitamente. Si el keyring está deshabilitado o bloqueado, `gear --profile trabajo --ephemeral` solicita una clave para esa ejecución. Repetí `gear login --profile trabajo` para rotar la clave. `gear logout --profile trabajo` borra la copia local y conserva el perfil. Para revocarla en origen, usá el panel del proyecto.

## Usar el plan de ChatGPT

Con un plan, una cuenta y un workspace elegibles para [Sign in with ChatGPT](https://developers.openai.com/siwc/token-sharing-open-source), ejecutá:

```text
gear profiles add personal --chatgpt
gear login --profile personal
gear doctor --profile personal --online
gear models --profile personal
gear --profile personal --model MODELO
```

Elegí la cuenta y el workspace en el navegador y concedé el permiso de uso del plan. Usá como `MODELO` un identificador del catálogo. La TUI muestra la cuenta vinculada y el modelo de la ejecución. Consultá el consumo en [Ajustes de ChatGPT → Uso](https://chatgpt.com/settings/usage).

Si preferís abrir el navegador vos, agregá `--no-browser` al login. Si falta el permiso del plan, usá `gear login --profile personal --consent`. `gear logout --profile personal` cierra la sesión y conserva el registro de esa cuenta para reconectarla.

## Probar la llamada a una herramienta

Desde la TUI, enviá `/test-tool`. El motor habilita solo `gear_test`, muestra la solicitud y su resultado correlacionado y vuelve a consultar al modelo. El simulador no usa red; los perfiles reales consumen la modalidad seleccionada. Las conversaciones normales no ofrecen herramientas hasta habilitar un workspace.

Cada turno tiene un máximo de cuatro solicitudes de modelo, cuatro llamadas, cinco minutos, 256 KiB de texto y 100.000 tokens reportados. El último límite se comprueba después de recibir el uso, no es un tope de facturación. Esc cancela el turno; los fallos no se reintentan automáticamente.


Con un perfil configurado, ejecutá `gear test-tool --profile trabajo` para API key, o `gear test-tool --profile personal --model MODELO` para ChatGPT. La prueba hace dos solicitudes con streaming y usa consumo de la modalidad seleccionada. Solicita una única función inocua que devuelve `GEAR_TEST_OK`, envía ese resultado asociado a la llamada y muestra la respuesta final. El mensaje «Prueba de herramienta completada» confirma que ambas respuestas terminaron; verificá también el resultado mostrado. Para API key se admite `--ephemeral`. Esta prueba aislada sigue disponible para diagnosticar el transporte independientemente del motor.

La aceptación real de ambas modalidades fue confirmada como OK el 2026-12-13; para regresiones, seguí el [gate de autenticación](docs/providers-auth.md#gate-de-aceptación-h0) y registrá los resultados sin secretos.

## Trabajar sobre un proyecto (H2)

Ejecutá `gear` desde tu proyecto y elegí un perfil real o el simulador. Dentro del chat:

- `/workspace`: habilita el directorio actual; `/workspace RUTA` permite elegir otro. El modelo podrá leer, listar y buscar texto en esa carpeta.
- Pedí una modificación. Gear muestra el diff y exige Ctrl+Y para aprobar o Ctrl+N para rechazar. Re Pág / Av Pág permiten recorrerlo; Esc cancela.
- `/shell on`: habilita comandos locales con aprobación individual. **No es un sandbox del sistema operativo.** Un comando aprobado puede acceder fuera del proyecto y a la red. `/shell off` lo deshabilita.
- `/workspace off`: desactiva herramientas y descarta el contexto anterior enviado al modelo; el transcript local permanece visible.

El simulador admite `tool: NOMBRE JSON`, por ejemplo `tool: read_file {"path":"README.md"}`. Los perfiles reales utilizan lenguaje natural. No se reintentan automáticamente turnos con herramientas de workspace; cancelar no revierte cambios aprobados.

Gear informa al modelo la plataforma, arquitectura, raíz lógica, permisos y nombres de ejecutables detectados cuando habilitás shell, sin enviar PATH ni rutas absolutas como parte de ese contexto. Consultá [herramientas y seguridad](docs/tools-security.md) para límites, alcance y aceptación manual.

## Sesiones persistentes (H3)

Dentro de una conversación, enviá `/sessions` para seleccionar una sesión del perfil/modelo actual. `/new` comienza otra, `/session` muestra el último turno, `/review` confirma que revisaste una interrupción y `/session doctor` comprueba SQLite. Al restaurar, volvé a habilitar el workspace original y shell si los necesitás. No se reejecutan operaciones anteriores.

El almacén está fuera del proyecto en el directorio de configuración del usuario, bajo `your-gear/session-store/sessions.sqlite`. No depende de YTK. Contiene conversaciones y resultados potencialmente sensibles, sin cifrado de aplicación. Consultá [sesiones](docs/sessions.md) para límites, recuperación y eliminación.

## Gestión de contexto (H4)

Gear carga las instrucciones `AGENTS.md` del proyecto y permite indicar el alcance con `/context dir RUTA_RELATIVA` en la primera línea, seguido por la tarea. `/compact` solicita compactación en el siguiente envío; `/compact auto on|off` conserva la preferencia local. El historial completo se mantiene en SQLite. El presupuesto por bytes es aproximado y las métricas de caché se muestran cuando el proveedor las reporta. Ver [roadmap H4](docs/roadmap.md#evidencia-h4).

## Proveedores Anthropic y Ollama (H5.A)

Desde el menú inicial, elegí **Crear perfil Anthropic** o **Crear perfil Ollama local**. Ingresá un nombre y el identificador del modelo. Anthropic utiliza una API key guardada en el keyring o efímera; Ollama utiliza un servicio local ya instalado y un modelo descargado previamente, sin API key.

```bash
gear profiles add claude --provider anthropic --model MODELO
gear login --profile claude
gear models --profile claude
gear --profile claude
gear profiles add local --provider ollama --model MODELO_LOCAL
gear doctor --profile local --online
gear models --profile local
gear --profile local
```

En ambos casos probá `/test-tool` y luego habilitá un workspace de prueba. La compatibilidad de herramientas depende del modelo. Ollama se limita a `http://127.0.0.1:11434`; no se instala ni descarga modelos automáticamente. Elegí un modelo de inferencia local (no un modelo cloud). No hay login de Claude por suscripción. Modelos que requieren conservar bloques opacos de razonamiento quedan fuera del alcance inicial. Ver [proveedores y aceptación H5.A](docs/providers-auth.md#h5a-anthropic-y-ollama).

## Gemini y OpenRouter (H5.B)

Desde el menú inicial elegí **Crear perfil Gemini** o **Crear perfil OpenRouter**. Ambos usan API key propia (keyring o efímera), no una suscripción de Gemini. OpenRouter recibe un identificador concreto del tipo namespace/model; no se admite el router automático.

```bash
gear profiles add google --provider gemini --model MODELO
gear login --profile google
gear models --profile google
gear --profile google
gear profiles add router --provider openrouter --model NAMESPACE/MODELO
gear login --profile router
gear models --profile router
gear --profile router
```

Probá `/test-tool` y el flujo de workspace únicamente con modelos compatibles. Los modelos que requieren firmas o bloques de razonamiento opaco no están soportados en esta versión.

## Copilot SDK (H5.C, experimental)

El [diagnóstico opcional](experiments/copilot-sdk/README.md) usa el SDK oficial en un módulo Go separado. No está habilitado como proveedor del chat principal ni como motor de ejecución de workspace. Su activación requiere superar los gates de seguridad, sesiones y presupuesto del roadmap.

## Dirección

- Go, CLI y TUI nativas; UX desde el primer incremento.
- API keys y suscripciones por mecanismos oficiales, sin cambios de facturación silenciosos.
- Herramientas, sesiones, contexto, permisos y recuperación controlados por el harness.
- YTK y MCP opcionales; extensiones desacopladas.
- Distribución para Windows, Linux y macOS.

## Documentación

| Documento | Contenido |
|---|---|
| [Visión](docs/vision.md) | Misión, filosofía, alcance, principios y éxito |
| [Arquitectura](docs/architecture.md) | Componentes, stack, contratos y flujo |
| [Autenticación y proveedores](docs/providers-auth.md) | Modalidades, seguridad y validaciones |
| [Experiencia de usuario](docs/ux.md) | Onboarding, TUI, errores y accesibilidad |
| [Roadmap](docs/roadmap.md) | Hitos 0, 0.5 y 1–14, entregables, criterios y dependencias |
| [Distribución](docs/distribution.md) | Paquetes, instalación, actualización y rollback |
| [Robustez](docs/robustness.md) | Reintentos acotados y recuperación de interrupciones |
| [Observabilidad](docs/observability.md) | Uso, latencias, trazas por tarea y exportación local |
| [Subagentes](docs/subagents.md) | Planificación, revisión, límites compartidos y cancelación |
| [Extensiones](docs/extensions.md) | MCP por stdio, permisos, skills y ejemplos locales |
| [Memoria](docs/memory.md) | YTK opcional, notas por proyecto, privacidad y diagnóstico |
| [Sesiones](docs/sessions.md) | Persistencia, recuperación, privacidad y aceptación H3 |
| [Herramientas y seguridad](docs/tools-security.md) | Workspace, permisos, límites y pruebas H2 |
| [Calidad y evaluación](docs/quality.md) | Pruebas, seguridad, métricas y releases |
| [Decisiones](docs/decisions/0001-foundations.md) | Fundamentos aceptados y propuestas abiertas |

Referencia educativa: [Build Your Own Coding Agent](https://www.byoharness.dev/). Proyecto independiente de Your Gear V1.

## Contribución y estado

Cada incremento tendrá un PR, pruebas reproducibles y actualización del roadmap cuando corresponda. H0.D y H0.5 tienen aceptación manual OK confirmada. Cada hito posterior ampliará la interfaz para sus propias funciones.

**Recovery Center:** al iniciar, Gear notifica sesiones pendientes y abre el selector al elegir la identidad original. F2 o `/recovery` permiten volver; revisar, continuar, consultar en solo lectura o archivar sin borrar. El Recovery Context recupera evidencia acotada del turno parcial solo al enviar una nueva instrucción explícita. Ver [sesiones](docs/sessions.md).
