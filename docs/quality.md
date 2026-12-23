# Calidad, seguridad y evaluación

## Estrategia
- Unit tests para reducer TUI, políticas, contratos, serialización y límites.
- Tests de integración con servidores fake/httptest, SQLite temporal y workspaces aislados.
- Tests contractuales por proveedor: streaming, tool calls fragmentadas, usage ausente, errores y cancelación.
- Tests de seguridad: rutas fuera del workspace, symlinks, comandos rechazados, prompts/outputs no confiables y secretos redactados. Permisos no equivalen a sandbox de OS; documentar límites.
- Tests de recuperación: cortes de stream, 429, timeout, refresh concurrente, reinicio y checkpoints; nunca duplicar efectos ambiguos.
- CI desde H0: gofmt, go vet, go test, race detector donde sea compatible; matriz OS, versiones fijadas y revisión de dependencias progresiva. Sin credenciales reales en PRs.

## Pruebas manuales de producto
Usar ejecutable, workspace de prueba y tareas realistas, no únicamente comandos aislados. Registrar OS, versión/commit, modalidad de auth (sin secretos), modelo, tarea, resultado, tiempos y errores. Probar primera ejecución, cancelación, reanudación, aprobaciones, memoria on/off, cambio de perfil y límites según hito. Los smoke tests de proveedores reales serán opt-in y no se confundirán con mocks.

## Evaluación de rendimiento
Definir un conjunto reproducible de tareas (lectura/análisis, bugfix, refactor, feature, tests) con repos y criterios de éxito versionados. Comparar modo directo y SDD manteniendo modelo, perfil, versión de repo y condiciones equivalentes; repetir y reportar dispersión. Medir:
- Éxito funcional: tests, criterios, revisión y cambios fuera de alcance.
- Tiempo total y primer token, herramientas, reintentos, intervención y recuperación.
- Tokens de entrada, salida, caché cuando el proveedor los informa; desconocido ≠ cero.
- Costo estimado solo si existe precio conocido; suscripción no equivale a costo por token ni saldo visible.
- UX: éxito de onboarding, intentos y salidas de error.

No establecer umbrales numéricos arbitrarios antes de obtener baseline. Registrar regresiones y acordar objetivos tras las primeras mediciones.

## Distribución
Releases versionados, binarios multiplataforma, checksums, notas y rollback. Evaluar firma, SBOM y reproducibilidad en H13. Telemetría local por defecto, exportación explícita, sin prompts/código/secretos por defecto. Antes de preproducción documentar limitaciones y riesgos residuales.

## Registro de aceptación H0–H4

Fecha de confirmación: 2026-12-13. Fuente: confirmación explícita del responsable del proyecto de que realizó las validaciones manuales restantes y solicita registrarlas como OK. La aceptación se registra como reportada por el usuario, no como una nueva ejecución independiente del agente.

| Hito | Alcance de la aceptación manual confirmada | Resultado |
|---|---|---|
| H0 / H0.D | Autenticación con API key y plan ChatGPT, streaming, tool calling, gestión de credenciales, errores y recuperación | OK reportado |
| H0.5 | Onboarding, conversación, perfiles, diagnóstico, cancelación y UX | OK reportado |
| H1 | Agent loop, tool calls, límites y cancelación | OK reportado |
| H2 | Workspace, lectura, edición, aprobaciones, shell y controles de seguridad documentados | OK reportado |
| H3 | Persistencia, reanudación, cierre ordenado, Recovery Center y Recovery Context | OK reportado |
| H4 | Instrucciones de proyecto, presupuesto de contexto, compactación durable y caché con proveedor real | OK reportado |

Evidencia automatizada independiente: [Go CI de main #35](https://github.com/lucasjaviluna/your-gear-v2/actions/runs/49158754465), commit `d1e00decfd8a15155312a71ddc70f37891bc8a64`, resultado success en Linux, Windows y macOS. [PR H4 #12](https://github.com/lucasjaviluna/your-gear-v2/pull/12) mergeado.

La confirmación manual es global: no se suministraron logs, modelos, versiones de SO, matriz detallada por escenario/modalidad/plataforma, ni valores de latencia o tokens. No se inventan esos datos ni se equipara la matriz automatizada a una matriz manual. Se cierra el pendiente de aceptación manual de H0–H4 según el responsable; las limitaciones técnicas conocidas y los procedimientos de regresión se mantienen. No se declara aceptación de H5–H14 ni aptitud de producción.

## Regresiones de H6 y H7

Desde la raíz del repositorio, ejecutá las pruebas específicas sin credenciales ni llamadas a modelos reales.

```sh
go test -count=1 ./internal/classify ./internal/workflow ./internal/session ./internal/tui
```

| Área | Qué se comprueba |
| --- | --- |
| Clasificación | Rutas, respuesta fragmentada, límites, errores, llamadas de herramientas inesperadas, cancelación y métricas del simulador v1. |
| TUI | Respuesta tardía descartada, revisión manual de tareas ambiguas, edición y reanudación de la versión guardada. La implementación espera aprobación y permite rechazar una escritura. La especificación y la verificación reciben solo herramientas de lectura incluso con el shell habilitado. |
| Sesiones | Migración de una base temporal con estructura v2, historial y preferencia de compactación. Aislamiento por perfil, persistencia del plan y reemplazo de muestras calificadas. |
| Métricas | Separación de modalidades, suma de tiempos por etapa y exclusión de consumos parciales del promedio de tokens. |

La prueba de migración reconstruye el esquema v2 en un directorio temporal. Para la aceptación manual, usá una copia de sesiones anteriores con Gear cerrado y conservá el original. Los binarios limitados a v2 rechazan la base migrada a v3.

Siguen pendientes las pruebas interactivas de [H6](classification.md#aceptación-interactiva-pendiente) y [H7](planning.md#aceptación-pendiente). Registrá versión de Gear, sistema operativo, perfil sin credenciales, modelo y resultados. Para comparar ejecución directa y SDD, usá el mismo caso y modelo en copias limpias. Diferenciá consumo desconocido de cero tokens.

## H11 · Medición del journal

Prueba local en Linux amd64 con Go 1.26.4. Se midieron tres series de 20 turnos sintéticos por tamaño con `BenchmarkJournalStream`. Los tiempos por turno de las tres series estuvieron entre 0,17 y 0,32 ms para un fragmento y entre 2,83 y 3,38 ms para 100 fragmentos. La prueba mide el registro completo en SQLite en este entorno. No aísla el costo incremental de H11 ni representa la latencia del modelo o el rendimiento de otros discos.

La prueba en pseudoterminal con el simulador verificó cuatro consultas y dos lecturas en una delegación de dos roles, la vista previa sin escritura y el JSON local sin el contenido ni la ruta del archivo de prueba. Ver [procedimiento y aceptación pendiente](observability.md#prueba-reproducible).
