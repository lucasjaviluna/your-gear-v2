# Experiencia de usuario

Diseño conceptual; validar con pruebas de uso y no solo tests unitarios.

El hito [H0.5](roadmap.md#h05-tui-para-capacidades-existentes) construye la TUI para las capacidades disponibles en H0. Las pantallas y controles de herramientas, sesiones, planificación y conectores se incorporan junto con sus respectivos hitos posteriores.

## Primera ejecución
```mermaid
flowchart TD
  A[gear] --> B[Seleccionar proveedor]
  B --> C[Seleccionar modalidad disponible]
  C --> D[Login navegador / ingresar API key / local]
  D --> E{Validar credenciales}
  E -->|OK| F[Seleccionar modelo compatible]
  E -->|Error| G[Explicar error y acción]
  G --> C
  F --> H[Conversación TUI]
```

Todas las pantallas permiten volver, cancelar y obtener ayuda; errores nunca dejan un callejón sin salida. El modo no interactivo no intenta abrir una TUI ni pedir input inesperado. Si falla el navegador, ofrecer instrucciones oficiales aplicables al flujo o volver. Nunca mostrar una modalidad no soportada como disponible.

## Pantalla principal conceptual
```text
 YOUR GEAR                  workspace · branch
 OpenAI / ChatGPT plan     Model: <selected>
 ------------------------------------------------
 You > Refactoriza el servicio y agrega tests
 Gear > Analizando dependencias...
   Read service.go                       OK
   Proposed edit                  [review]
 ------------------------------------------------
 Task: Refactor | Complexity: medium | Plan: 1/3
 Context: 24% | Input/output tokens: <reported>
 Memory: off | MCP: off
 > _
 /model /login /memory /stats /help
```
Valores ilustrativos; campos avanzados aparecen al implementar su hito. No inventar tokens, porcentaje de contexto o saldo.

## Interacción
- Conversación con streaming, scroll, edición multilínea, historial de entrada, selección/copia según terminal.
- Acciones visibles: cancelación, reintento seguro, cambio de perfil/modelo, ayuda.
- Aprobación: herramienta, argumentos relevantes, diff y alcance; aceptar, rechazar, volver. Mostrar claramente si una acción puede tener efectos.
- Estados de sesión: idle, running, awaiting approval, cancelled, failed, completed. No bloquear UI durante IO.
- Clasificación y plan editables/revisables según workflow; aprobar tareas complejas antes de ejecutar.
- Comandos previstos: /help, /model, /login, /logout, /session, /stats, /memory, /mcp.
- Activación/desactivación de conectores sin reinstalar ni perder datos; estado y diagnóstico accesibles.

## Criterios UX
Navegación por teclado; adaptación a tamaño de terminal y colores reducidos; contraste y estados textuales; errores con causa y acción; restaurar terminal en salida y cancelación. Probar manualmente en Windows, Linux y macOS con escenarios reales. Medir éxito de onboarding, tiempo hasta primer mensaje y recuperación de fallos; fijar objetivos tras baseline.

## H2: workspace y aprobación

`/workspace [ruta]` habilita herramientas y muestra la raíz seleccionada; `/workspace off` las desactiva y descarta contexto. Shell requiere `/shell on`. La TUI presenta el diff o el ejecutable y sus argumentos, espera Ctrl+Y/N y permite recorrer el preview con Re/Av Pág. Esc cancela; no se reintentan turnos de workspace con Ctrl+R. La aprobación no se deduce de un prompt ni se conserva para llamadas siguientes. Cancelar o rechazar no revierte efectos ya aprobados. Consultar [pruebas de uso](tools-security.md#aceptación-manual).

H3: el selector y la reanudación de sesiones usan SQLite propia de YG2 incluso sin YTK instalado. El usuario debe volver a habilitar capacidades de workspace y shell al reanudar; no se restauran aprobaciones antiguas. El contexto de entorno se vuelve a generar en cada turno activo de workspace.

H3 incorpora `/sessions` con selector por flechas y Enter; `/new`, `/session`, `/review`, `/session doctor`, `/resume ID` y `/delete ID confirm`. El selector filtra por identidad del perfil/modelo actual. Restaurar no activa herramientas ni shell; el usuario debe confirmar el workspace original. Si hay un turno parcial se muestra diagnóstico y se solicita revisión antes de un nuevo prompt. Ctrl+R queda deshabilitado para turnos persistidos fallidos: usar revisión y una nueva instrucción explícita.

Esc cancela el turno persistido; Ctrl+C y Ctrl+B solicitan primero cancelación. Un segundo Ctrl+C puede solicitar salir mientras se cancela; el lifecycle externo a la TUI espera el cierre del worker. Ctrl+B no abandona el chat hasta que termine. Las señales externas disparan cierre ordenado con espera acotada y recuperación posterior si no se confirma el cierre. No se restaura una aprobación cancelada.

Recovery Center: aviso global al iniciar, apertura automática tras seleccionar identidad con pendientes, F2 y /recovery. Selector con estado y extracto de tarea; Enter muestra diagnóstico desplazable, C revisé y quiero continuar, L solo lectura, A archivar/desarchivar, Esc volver sin ejecutar. La continuación prepara el workspace y luego un prompt editable, nunca envía automáticamente. /sessions permite consultar también archivadas.

## Aceptación H0.5–H4

**Resultado de aceptación (2026-12-13): OK**, según confirmación del responsable del proyecto. Ver [registro de aceptación H0–H4](quality.md#registro-de-aceptación-h0h4). Los procedimientos se conservan para futuras regresiones; no se dispone de un desglose de resultados por entorno.

## H5.A: perfiles adicionales

El menú incluye creación de perfiles Anthropic y Ollama. Anthropic reutiliza el ingreso oculto, almacenamiento o modo efímero, diagnóstico y catálogo. Ollama tiene menú local sin ingreso de secretos, selección de modelos instalados y diagnóstico de servicio/modelo. La selección de catálogo cambia el modelo de la conversación, no el perfil guardado. El error de conexión permite volver o reintentar sin cambiar de proveedor.

## H5.B–C

Gemini y OpenRouter reutilizan los flujos de perfiles API key, catálogo, diagnóstico, sesión efímera y conversación. La identidad visible distingue proveedor, modalidad, perfil y modelo. Copilot SDK se prueba desde un ejecutable opcional separado, sin entrada en TUI ni acceso a workspace hasta validar sus gates.

## H9 · Extensiones del chat

Con un workspace habilitado, `/mcp` y `/skills` muestran la ayuda y la lista local. La barra de estado identifica la skill y la cantidad de servidores activos. Las previsualizaciones se revisan con Re Pág y Av Pág. Ctrl+Y confirma, Ctrl+N o Esc cancelan. La activación se pierde al reconectar el workspace o cambiar de sesión. Ver [ejemplos y límites](extensions.md).

## H10 · Subagentes en el chat

`/delegate planner|reviewer|both TAREA` muestra el progreso de cada rol dentro de la conversación. **Esc** o **Ctrl+C** cancelan el grupo. Consultá el último turno con `/session` y revisá interrupciones con **F2**. Ver [ejemplos y aceptación](subagents.md).

## H11 · Observabilidad

`/metrics` resume la sesión y `/metrics trace [ID]` permite revisar una tarea. Usá Re Pág y Av Pág para recorrer el informe. `/metrics export` anticipa el contenido y `/metrics export confirm` crea un archivo JSON local. Ver [comandos y ejemplos](observability.md).
