# Roadmap de Your Gear V2

Actualizado: 2026-12-22. H0, H0.5 y H1–H4 implementados, mergeados y con aceptación manual OK según confirmación del responsable del proyecto del 2026-12-13. H5.A (PR #14) y H5.B más spike H5.C (PR #15) mergeados. CI del PR #15 y CI de `main` #45 pasaron en Linux, Windows y macOS; ambos compilaron y ejecutaron vet en el módulo Copilot. Smoke tests reales H5.A–C pendientes. [H6.A–C](classification.md) integrado por PR #16. [H7.A–C](planning.md) integrado por PR #17. H6 y H7 tienen CI verde en `main` y aceptación interactiva pendiente. El [PR #18](https://github.com/lucasjaviluna/your-gear-v2/pull/18) consolidó las pruebas de H6–H7. [H8.A–C](memory.md) integrados en el [PR #19](https://github.com/lucasjaviluna/your-gear-v2/pull/19), con aceptación manual pendiente. [H9.A–C](extensions.md) integrados en el [PR #20](https://github.com/lucasjaviluna/your-gear-v2/pull/20), con aceptación interactiva pendiente. [H10.A–C](subagents.md) integrados en el [PR #21](https://github.com/lucasjaviluna/your-gear-v2/pull/21) con [CI de main verde](https://github.com/lucasjaviluna/your-gear-v2/actions/runs/51220330816). [H11.A–C](observability.md) implementados. Ambos requieren aceptación con modelos reales. [H12.A–C](robustness.md) implementados con aceptación manual pendiente. [H13.A–C](distribution.md) implementados con aceptación manual pendiente. H14 pendiente. Ver [registro de aceptación](quality.md#registro-de-aceptación-h0h4).

## Hitos e incrementos

H4 carga el `AGENTS.md` raíz y, en un workspace habilitado, la primera línea `/context dir RUTA_RELATIVA` seguida de la tarea en otra línea incluye las instrucciones de los directorios ancestros hasta la ruta indicada para ese turno. El presupuesto es una aproximación por bytes de la representación interna. Para GPT-4.1 y GPT-5.2 por API toma la ventana publicada, reserva 4096 para salida y 1024 de margen. Para otros modelos y el plan ChatGPT usa el límite local de 128 KiB.

Cerca del límite prepara un extracto de turnos confirmados y conserva el historial completo. Al reabrir reutiliza el último extracto de un turno completado. `/compact` solicita un extracto en el siguiente envío y `/compact auto on|off` guarda la preferencia en SQLite para la identidad seleccionada.

La TUI muestra tokens de caché cuando el proveedor los reporta. Para evaluar el comportamiento real, usar un perfil autorizado, enviar dos solicitudes cuyo prefijo largo se mantenga estable y registrar modelo, modalidad, tokens de entrada, tokens de caché y latencia. Repetir con un prefijo modificado. Registrar por separado cero reportado y ausencia de medición. La validación manual de caché fue confirmada como OK el 2026-12-13; no se aportaron valores de tokens ni latencia. Ver la [guía de caché de OpenAI](https://developers.openai.com/api/docs/guides/prompt-caching).

| Hito                                 | Incrementos / entregables                                                                                                                                                                                             | Criterios de aceptación / evidencia                                                                                                           |
| ------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| H0 Fundaciones y auth                | A: Go, CLI/TUI mínima, CI, fake provider. B: perfiles, keyring, API key OpenAI. C: OAuth ChatGPT y diagnóstico. D: streaming y tool-call spike, pruebas reales.                                                       | Onboarding reversible; API key y plan elegible probados separadamente; gate completo de [auth](providers-auth.md); sin fallback silencioso.   |
| H0.5 TUI para capacidades existentes | A: conversación y navegación. B: onboarding, perfiles y modelos. C: diagnóstico, recuperación y pulido multiplataforma.                                                                                               | Flujos y criterios detallados en [H0.5](#h05-tui-para-capacidades-existentes); pruebas automatizadas y manuales con evidencia por plataforma. |
| H1 Agent loop                        | A: contratos mensajes/eventos. B: turnos streaming y tool calls. C: cancelación, budgets y terminación.                                                                                                               | Fixtures de múltiples turnos, llamadas y errores; límites y cancelación reproducibles.                                                        |
| H2 Tools y seguridad                 | A: lectura/listado/búsqueda. B: escritura/edición con diff. C: shell, permisos, rutas, límites y contexto de entorno por solicitud.                                                                                   | Rechazos sin efectos; pruebas de traversal/symlinks, timeout, output cap y aprobaciones.                                                      |
| H3 Sesiones                          | A: SessionStore, SQLite exclusiva de YG2, migraciones versionadas. B: historial estructurado, eventos, aprobaciones y checkpoints. C: selector TUI, reanudación, diagnóstico y referencia opcional de sesión externa. | Reinicio sin YTK conserva sesiones; estado incompleto visible; no reejecutar efectos ambiguos ni restaurar permisos automáticamente.          |
| H4 Contexto                          | A: instrucciones AGENTS.md y presupuesto. B: compactación. C: caching y evaluación.                                                                                                                                   | Contexto respeta límite y mantiene integridad de tool calls; uso estimado separado del real.                                                  |
| H5 Proveedores                       | A: Anthropic API y Ollama. B: Gemini/OpenRouter según evaluación. C: Copilot SDK opcional.                                                                                                                            | Matriz de capabilities, tests contractuales y smoke autorizado por integración; sin auth no permitida.                                        |
| H6 Clasificación                     | A: esquema y clasificador LLM. B: routing y complejidad. C: evaluación, override y fallback seguro.                                                                                                                   | Dataset versionado, métricas por clase, override visible; clasificación no ejecuta acciones.                                                  |
| H7 Planificación/SDD                 | A: plan, aprobación y edición. B: workflow specs/implementación/verificación. C: modo directo vs SDD.                                                                                                                 | Plan editable; trazas y criterios verificables; benchmarks comparables con/sin SDD.                                                           |
| H8 YTK                               | A: conector y health. B: instalación/config opcional. C: memoria curada, correlación de sesiones, activación/desactivación y reactivación.                                                                            | Sin YTK funciona normal; al desactivar no se envía contexto ni se borra DB; al reactivar se reutiliza instancia compatible.                   |
| H9 MCP/skills                        | A: config y descubrimiento MCP. B: permisos, lifecycle y errores. C: skills y extensiones.                                                                                                                            | Servidor caído no rompe core; tools externas pasan gate; skills con alcance y procedencia.                                                    |
| H10 Subagentes                       | A: contratos y contexto aislado. B: planner/reviewer. C: límites, concurrencia y cancelación.                                                                                                                         | Delegación acotada, presupuestos compartidos, permisos no escalables y resultados correlacionados.                                            |
| H11 Observabilidad                   | A: eventos, logs y uso. B: métricas/trazas por tarea. C: reportes/exportación opt-in.                                                                                                                                 | Tokens/latencia/modelos/workflows trazables; redacción de secretos; estimaciones marcadas.                                                    |
| H12 Robustez                         | A: taxonomía errores/retries. B: checkpoints y recuperación. C: fallos inyectados, concurrencia.                                                                                                                      | Fallos reproducibles, backoff acotado, cancelación y ausencia de duplicación de efectos.                                                      |
| H13 Distribución                     | A: builds Windows/Linux/macOS. B: GoReleaser y checksums. C: instalación, actualización y rollback.                                                                                                                   | Binarios verificados en matriz; smoke limpio por OS; documentación de instalación y recuperación.                                             |
| H14 Preproducción                    | A: tareas reales y onboarding. B: comparación con/sin SDD, rendimiento y tokens. C: correcciones y release candidate.                                                                                                 | Evidencias manuales y automatizadas, límites conocidos, reporte de resultados y decisión de salida.                                           |

## Dependencias y ejecución

H0.5 se desarrolla después de la implementación de H0 y antes de H1; la validación real restante de H0.D puede avanzar en paralelo. H0 bloquea la aceptación de H1 como compromiso de producto (se permiten prototipos aislados), y H0.5 debe completarse antes del desarrollo planificado de H1. Cada hito posterior incluye la integración y pruebas de TUI correspondientes a sus capacidades. H1 precede herramientas y sesiones; H3 precede recuperación durable, H4 precede compactación avanzada y memoria contextual; H6 precede routing de H7. H8/H9/H10 dependen de contratos de permisos, contexto y sesión. Seguridad, UX, telemetría básica y manejo de errores comienzan temprano, aunque tengan hitos específicos de madurez. H13 requiere matriz estable; H14 requiere capacidades comprometidas verificadas.

Agrupar incrementos coherentes en un PR cuando sea viable; no agrupar cambios riesgosos solo por cantidad. Cada PR indica hito, alcance, tests, cambios de diseño y pendientes. No cerrar por merge solamente: distinguir implementado, validado y bloqueado. Evidencia real requerida para auth, TUI y distribución.

## Definición de terminado

Código y docs alineados; tests y CI verdes; escenarios manuales cuando aplican; sin secretos ni regresiones conocidas críticas; criterios de aceptación evidenciados; limitaciones registradas. No marcar validación manual como superada sin resultados reales.

## H0.5 TUI para capacidades existentes

Objetivo: operar desde una TUI coherente las capacidades de H0 ya implementadas. Mantener la CLI y las modalidades explícitas; no habilitar herramientas generales, sesiones persistentes ni capacidades de hitos posteriores. La función inocua de `test-tool` continúa siendo un diagnóstico aislado.

- **H0.5.A — Conversación y navegación:** diseñar la pantalla principal y sus estados; streaming, scroll, edición multilínea e historial de entrada; ayuda y atajos visibles; cancelación y salida con restauración de terminal. Mostrar proveedor, modalidad, perfil, modelo y uso cuando se informe.
- **H0.5.B — Onboarding y perfiles:** seleccionar simulador o perfil existente, crear perfiles, conectar API key o ChatGPT, elegir modelo disponible y entrar a conversar; permitir volver o cancelar, reintentar y cerrar sesión. Mantener ingreso oculto, keyring o modo efímero existente, consentimiento OAuth y selección explícita de cuenta, modalidad y modelo.
- **H0.5.C — Diagnóstico y pulido:** exponer estados y diagnósticos existentes, errores con acciones recuperables, accesibilidad por teclado, redimensionamiento y colores reducidos; verificar que la interfaz permanezca receptiva durante operaciones de red y que no se filtre información sensible.

**Aceptación:** recorridos completos para simulador, API key y ChatGPT sin cambiar silenciosamente de modalidad o costo; cancelación y reintento sin corromper estado; texto y controles utilizables en terminales pequeñas; pruebas automatizadas de estados y navegación y pruebas manuales documentadas en Windows, Linux y macOS, incluidas restauración de terminal y accesibilidad básica. Registrar evidencia real por modalidad sin secretos y distinguir pruebas pendientes o no disponibles. Las pruebas reales restantes de H0.D mantienen sus propios criterios.

## Próximo paso

Validar [H8](memory.md#aceptación-manual), [H9](extensions.md#aceptación-manual), [H10](subagents.md#aceptación-manual) y [H11](observability.md#aceptación-manual) en la terminal. El siguiente desarrollo es H14.A–C de preproducción.

En paralelo, completar las pruebas reales de H5, la evaluación de H6 con perfiles autorizados y el recorrido interactivo de H7. Ver [regresiones automatizadas y aceptación pendiente](quality.md#regresiones-de-h6-y-h7).

## Evidencia H13

H13 configura GoReleaser, paquetes para seis combinaciones, checksums y atestaciones de procedencia. CI genera snapshots y prueba paquetes nativos en Linux, Windows y macOS. La instalación, actualización y vuelta atrás se realizan siguiendo la [guía](distribution.md), sin actualizador automático. La publicación real y la aceptación manual siguen pendientes.

## Evidencia H12

H12 agrega reintentos acotados para errores HTTP temporales anteriores a la respuesta, aviso en TUI y propagación de cancelación. Se conservan los checkpoints y el flujo explícito de recuperación de H3. Tests adicionales verifican fallo del journal, respuesta parcial y ausencia de repetición de un efecto aprobado. Ver [alcance y aceptación pendiente](robustness.md).

## Evidencia H11

- **H11.A** incorpora eventos por solicitud del modelo, uso informado y un registro estructurado de campos permitidos en SQLite v4. Se conserva la información de cobertura.
- **H11.B** correlaciona las etapas de SDD, la clasificación aceptada, la actividad de herramientas, los tiempos de aprobación y el desglose de subagentes.
- **H11.C** presenta el resumen y la traza en la TUI y permite exportar explícitamente un JSON local de la sesión.
- Se verificaron migración, aislamiento, uso parcial, persistencia, cancelación, redacción y exportación en Linux con Go 1.26.4. La prueba automatizada en pseudoterminal usó el simulador. Queda la [aceptación con perfiles reales](observability.md#aceptación-manual).

## Evidencia H10

- **H10.A** incorpora delegación explícita, contexto privado por rol, herramientas de lectura limitadas por el padre y correlación de resultados en el turno de SQLite.
- **H10.B** permite pedir un plan, una revisión o ambos desde el chat. Los informes se presentan en orden estable y se conservan al reabrir la sesión.
- **H10.C** reparte las cuotas, limita la concurrencia a dos roles y cancela el trabajo pendiente ante interrupción, error o vencimiento.
- Pasaron las pruebas locales en Linux con Go 1.26.4, incluido el detector de carreras. Una prueba automatizada del ejecutable en pseudoterminal verificó dos lecturas con el simulador, inspección del turno, cancelación y conservación del historial. Queda pendiente la [aceptación con perfiles reales](subagents.md#aceptación-manual).

## Evidencia H9

- **H9.A** incorpora configuración por usuario, diagnóstico y descubrimiento paginado de herramientas MCP por stdio con el SDK oficial de Go.
- **H9.B** exige consentimiento para iniciar un servidor y una decisión por llamada. Se verifica el ejecutable y se contrasta el contrato de la herramienta antes de enviar los argumentos. Las pruebas usan un servidor local en otro proceso, con denegación, aprobación y desconexión.
- **H9.C** agrega skills de usuario y proyecto con procedencia, revisión previa, detección de cambios y contexto transitorio. Hay una [skill de ejemplo](../.gear/skills/revision-go/SKILL.md) y un [servidor de reglas](../examples/mcp-rules/main.go).
- Quedan pendientes la aceptación interactiva y las mediciones con perfiles reales. El transporte HTTP remoto, la autenticación remota y los plugins ejecutables quedan fuera de este alcance local.

## Evidencia H8

- **H8.A** incluye el contrato `MemoryConnector`, diagnóstico de versión y esquema, tiempos máximos y recuperación opcional en el turno.
- **H8.B** incorpora detección de binarios, descarga firmada desde la TUI, previsualización y activación por proyecto e identidad. No ejecuta el setup de otros hosts.
- **H8.C** cubre búsqueda acotada, notas y resúmenes confirmados, vínculo entre sesiones y reactivación de la misma base. La [prueba de integración](../.github/workflows/ytk.yml) usa YTK real y datos sintéticos. El [CI de integración #4](https://github.com/lucasjaviluna/your-gear-v2/actions/runs/50932752033) pasó en las tres plataformas tras reintentar el trabajo de macOS cancelado en cola. Queda pendiente la aceptación interactiva con un perfil autorizado.

## Evidencia H7

El [PR #17](https://github.com/lucasjaviluna/your-gear-v2/pull/17) incorporó planes editables, implementación y verificación, enrutamiento desde H6, trazas por etapa y cinco casos para comparar ejecución directa y SDD. Pasaron el [CI del PR](https://github.com/lucasjaviluna/your-gear-v2/actions/runs/50426733086) y el [CI de main #50](https://github.com/lucasjaviluna/your-gear-v2/actions/runs/50427009899). Falta validar la TUI, migrar una copia de sesiones reales de v2 a v3 y medir ambos modos con el mismo perfil según el [protocolo](planning.md).

## Evidencia H6

Clasificación LLM opcional, rutas con límites de herramientas y revisión manual. Compilación local en Windows correcta. En el dataset v1, el simulador acertó 15 de 16 casos en cada métrica global de clase, complejidad y ruta. Ver [resultados por clase y alcance](classification.md#evaluación-v1). Pasaron el [CI del PR #16](https://github.com/lucasjaviluna/your-gear-v2/actions/runs/50419632693) y el [CI de main #48](https://github.com/lucasjaviluna/your-gear-v2/actions/runs/50421056469). Quedan pendientes la aceptación interactiva y la medición con modelos reales.

## Evidencia H0.A

La CI ejecuta formato, vet, tests, compilación y ayuda de la CLI en Windows, Linux y macOS. Linux y macOS ejecutan también el detector de carreras. Los tests cubren streaming, cancelación, eventos tardíos y ejecución sin terminal. El [README](../README.md#probar-con-el-proveedor-simulado) documenta cómo probar el flujo interactivo.

La prueba con el ejecutable en una pseudoterminal de Windows comprobó que los fragmentos aparecen antes de la finalización, Esc cancela el turno, el siguiente turno puede completarse y Ctrl+C restaura los modos de la consola al salir. La aceptación manual restante fue confirmada globalmente como OK el 2026-12-13.

## Evidencia H0.B

Los tests con un servidor HTTPS local y credenciales sintéticas cubren validación del modelo, modalidad explícita, streaming y uso reportado, cancelación, HTTP 401/404/429 y finalización incompleta. Las pruebas de CLI cubren alta, listado, rotación fallida, logout y uso efímero sin leer ni escribir el keyring. En Windows, la prueba nativa con Credential Manager verificó guardado, lectura, rotación y eliminación de una credencial sintética; la pseudoterminal verificó el ingreso oculto, cancelación y restauración de la consola. La aceptación con una cuenta OpenAI autorizada fue confirmada como OK el 2026-12-13; conservar el [procedimiento de auth](providers-auth.md#prueba-real-de-api-key).

## Evidencia H0.C

Las pruebas con un servidor OAuth/HTTPS local y un JWKS de prueba verifican registro, state, PKCE, firma y nonce, continuidad de identidad, permiso ausente, rotación concurrente, revocación y almacenamiento cifrado. El transporte del plan tiene pruebas de catálogo, cuerpo de Responses y diagnósticos de admisión. En Windows se comprobó el diagnóstico de un perfil sin vincular y la lectura de una sesión sintética cifrada con una llave de Credential Manager. La prueba con cuenta ChatGPT real fue confirmada como OK; ver [H0.D](providers-auth.md#prueba-real-del-plan).

## Evidencia H1

Se agregan pruebas de múltiples rondas, correlación, rechazo de llamadas inesperadas, límites, timeout, conversación TUI y fixtures HTTPS en ambas modalidades. CI de main verde; aceptación manual OK confirmada el 2026-12-13. Procedimiento de regresión: abrir Gear, enviar un mensaje normal, ejecutar `/test-tool`, verificar solicitud, resultado y respuesta final, enviar otro mensaje, cancelar un turno y comprobar que el siguiente funciona. Repetir con simulador, API key y ChatGPT sin cambiar modalidad. Registrar modelo, modalidad, uso y errores sin secretos. H2 añade herramientas reales.

## Evidencia H2

H2.A: lectura/listado/búsqueda acotados a workspace explícito. H2.B: creación y edición de archivos con diff, decisión individual y verificación de cambios concurrentes. H2.C: ejecución de comandos opt-in, aprobación, límites de salida y timeout, controles de ruta y cancelación. Tests de autorización, rutas, symlinks, snapshots, argumentos, entorno, salida, timeout y TUI incorporados. CI de main verde y recorrido manual OK confirmado el 2026-12-13. Ver [herramientas y seguridad](tools-security.md), incluyendo limitaciones de aislamiento de shell, Windows y concurrencia externa. H3 y H4 ya están integrados. El contexto de plataforma se agrega a cada solicitud de workspace sin persistirlo como historial; el inventario de ejecutables solo se consulta con shell habilitado.

## H3 — Persistencia operacional independiente

Decisión aceptada: [ADR 0002](decisions/0002-session-persistence.md). SQLite propia de YG2; preferencia por `database/sql` y `modernc.org/sqlite`, con versión compatible fijada al implementar H3.A. YTK no se instala ni se consulta para abrir, guardar o reanudar sesiones.

- **H3.A:** repositorio `SessionStore`, ruta local de datos de aplicación fuera del workspace, migraciones numeradas y transaccionales, identidades de sesión/proyecto/perfil/modelo sin credenciales, límites de retención y permisos de archivos; tests de apertura, reapertura, migración y error de almacenamiento.
- **H3.B:** historial estructurado y ordenado, eventos relevantes, llamadas/resultados, decisiones de aprobación y checkpoints durables antes/después de efectos. Una escritura no confirmada se marca como ambigua y no se repite. No almacenar canales, closures, credenciales ni instrucciones transitorias del entorno. Una aprobación histórica nunca autoriza una operación futura.
- **H3.C:** selector de sesiones y reanudación TUI, detección de turnos interrumpidos, validación del workspace/perfil/modelo, diagnóstico y recuperación explícita. Referencia externa opcional y nullable para H8, sin cliente YTK ni lectura de su base en H3. Reconstruir contexto operativo del host al reanudar; permisos desactivados hasta autorización explícita. Tests de reinicio, aislamiento entre sesiones y recuperación de efectos inciertos.

La implementación de `MemoryConnector` y la asociación efectiva de sesiones YTK quedan en H8, con su DB independiente y acceso por contratos públicos MCP/CLI. H4 amplía contexto con instrucciones de proyecto, presupuesto y compactación sin duplicar contexto transitorio.

## Evidencia H3

H3.A–C integrados en main mediante el PR #11. Incluye SQLite propia (`modernc.org/sqlite` v1.58.0), migración v1, `SessionStore`, registro durable de eventos e intención antes de efectos, historial confirmado, selector y recuperación en TUI. Límite de una instancia escritora local por usuario; sin dependencia de YTK. Tests de reapertura, aislamiento, bloqueo, revisión, fallo de checkpoint y restauración sin replay. El usuario informó que la prueba manual propuesta de sesiones y recuperación fue satisfactoria; no se detallaron todos los escenarios ni plataformas. `go test ./...` pasó en Windows. Las pruebas reales restantes por modalidad y plataforma siguen pendientes. Ver [sesiones](sessions.md). H4.A–C se integran después mediante el PR #12.

H3.C incluye cierre ordenado: espera explícita de finalización del runtime y checkpoint antes de cerrar SQLite; cancelación por teclado y señales del proceso; fallback acotado ante worker no cooperativo y recuperación por checkpoints. Pruebas de cierre agregadas; aceptación manual OK reportada el 2026-12-13.

H3.C ampliado con Recovery Center visible al iniciar, selector diferenciado por estado, revisión navegable, solo lectura, archivo reversible y RecoveryContext estructurado y acotado. Continuación explícita con estado durable recovering; evidencia en mensaje de usuario, política fija del runtime y permisos nuevos. CI de main verde y aceptación manual de esta ampliación OK reportada el 2026-12-13.

## Evidencia H4

H4.A–C integrados mediante PR #12: instrucciones de proyecto, presupuesto aproximado de contexto, compactación durable y métricas de caché cuando se informan. Aceptación manual OK confirmada por el responsable el 2026-12-13; CI de main #35 verde. No se suministraron valores numéricos de caché, tokens ni latencia.

## Evidencia H5.A

Implementación mergeada (PR #14): transportes nativos HTTP, SSE de Anthropic Messages y NDJSON de Ollama Chat, catálogo y diagnóstico, perfiles persistentes, keyring/efímero para Anthropic, modo local sin credenciales para Ollama, selector TUI, tool calling y uso reportado. Fixtures contractuales y pruebas de perfiles incluidas. CI del PR #14 verde; smoke tests reales pendientes. Los modelos con razonamiento obligatorio no son compatibles con la representación de historial actual.

## Evidencia H5.B y H5.C

H5.B: perfiles Gemini y OpenRouter, transporte Chat Completions SSE, catálogo, diagnóstico, tools correlacionadas y uso reportado. Fixtures de dos rondas y errores incluidos. Se rechaza historial opaco no representable (p. ej. firmas de pensamiento); compatibilidad real depende del modelo. OpenRouter usa modelo explícito, sin fallback solicitado y sin proveedor alternativo configurado en Gear. CI del PR #15 y de `main` #45 pasaron en Linux, Windows y macOS. H5.C: módulo experimental separado que utiliza SDK oficial de Copilot v1.0.13, verifica autenticación/catálogo y permite smoke fijo sin herramientas. Ambos CI compilaron y ejecutaron vet en ese módulo; smoke con cuenta autorizada, validación real de denegación de herramientas y cancelación siguen pendientes. No es todavía un adaptador Streamer ni una opción de TUI: el SDK posee su propio loop, persistencia y presupuesto. Antes de permitir trabajo de workspace faltan diseño de runtime externo con checkpoints y uso por llamada. No marcar H5 cerrado por el merge. Ver [proveedores](providers-auth.md#h5b-gemini-y-openrouter) y [experimento](../experiments/copilot-sdk/README.md).
