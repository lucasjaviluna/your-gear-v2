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
