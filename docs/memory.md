# H8 · Memoria de proyecto con YTK

Gear guarda las conversaciones y los checkpoints en su propia [base de sesiones](sessions.md). YTK conserva conocimiento seleccionado para reutilizar en otras tareas. Podés trabajar sin instalar YTK, incluso cuando abrís una sesión que tiene una referencia externa.

## Primer uso

1. Abrí un chat con el perfil elegido y habilitá el proyecto con `/workspace RUTA`.
2. Escribí `/memory` para consultar el estado y los comandos. La opción empieza desactivada.
3. Si ya tenés `ytk-memory` 0.1.14 en el PATH, pasá al siguiente paso. Si necesitás el binario, usá `/memory install` y revisá el destino. **Ctrl+Y** descarga e instala. **Esc** descarta la propuesta. La instalación no habilita consultas.
4. Usá `/memory on`. Revisá el perfil, proyecto, área, operación de creación o reutilización, base, ruta y hash del ejecutable. Confirmá con **Ctrl+Y** solo si confiás en su procedencia y aceptás que el modelo del perfil reciba las notas recuperadas. Las teclas Re Pág y Av Pág permiten revisar el texto.
5. Ejecutá `/memory doctor` para comprobar versión y almacenamiento. La indicación **YTK** en la barra de estado muestra que la opción está activa. Una consulta fallida deja un aviso y permite completar la tarea sin memoria.

## Guardar y reutilizar conocimiento

Una vez completado un turno en el proyecto, podés registrar una decisión, un hallazgo, una convención, una preferencia o un resumen. Por ejemplo, si el equipo decidió usar centavos, escribí lo siguiente en la TUI.

```text
/memory save decision Importes | El total se calcula en centavos y se redondea al mostrarlo.
/memory save discovery Redondeo | La diferencia aparecía al redondear cada línea por separado.
/memory save pattern Pruebas | Cubrir el carrito vacío y dos artículos con cantidades distintas.
/memory summary Quedó corregido el total del carrito. Falta revisar las devoluciones parciales.
/memory search centavos
```

Cada guardado abre una revisión independiente. **Ctrl+Y** confirma y **Esc** cancela. El formato general es `/memory save TIPO TÍTULO | TEXTO`. Se admiten `decision`, `discovery`, `pattern`, `preference` y `summary`. El título admite 160 bytes y el cuerpo 2048 bytes. El resumen lo escribe el usuario. Gear no exporta automáticamente la conversación, los archivos, las respuestas ni los resultados de herramientas.

Con un perfil real, pedí una tarea como «Revisá el cálculo de importes en el carrito». Gear consulta términos de la tarea en YTK y adjunta coincidencias al turno. La búsqueda explícita muestra resultados en la terminal sin llamar al modelo. Con el simulador usá la búsqueda explícita, porque éste repite la entrada como respuesta.

## Activación y privacidad

- `/memory off` detiene la recuperación y el guardado en ese proyecto e identidad. Conserva la configuración, el binario, las notas y las sesiones. `/memory on` permite revisar y reutilizar esa instancia. No se inyectan instrucciones permanentes en el sistema ni se modifican archivos de otros hosts.
- El consentimiento se asocia a la ruta canónica y a la identidad de sesión de Gear, que incluye perfil y modelo. Cambiar de identidad requiere habilitar la integración por separado. Los perfiles que habiliten memoria en el mismo proyecto pueden consultar las mismas notas. La separación por perfil controla la activación, no constituye una frontera de acceso a los datos.
- Los datos locales se ubican bajo `os.UserConfigDir()/your-gear/memory`. Gear guarda el binario gestionado en `bin/0.1.14`, las preferencias en `profiles` y las bases nuevas en `projects`, separadas por ruta. Mover el proyecto cambia la clave de configuración.
- Si hay un `.ytk-memory.json` en la raíz, se reconocen `project_slug` o `projectId`, `default_area` y una base existente dentro de `.ytk-memory/`. El nombre predeterminado es `ytk-memory.sqlite`. Se rechazan rutas redirigidas y bases externas referidas desde el checkout. Sin configuración se propone una base privada de Gear para YTK. No se buscan bases arbitrarias en el disco.
- Las herramientas de archivos de Gear excluyen `.ytk-memory/` y `.ytk-memory.json`. El shell aprobado por el usuario tiene los permisos del proceso. Evitá pegar secretos. El filtro de patrones sensibles es parcial y el almacenamiento carece de cifrado de aplicación.
- Desactivar la memoria no retira datos ya enviados al proveedor ni respuestas anteriores que hayan mencionado una nota. Usá `/new` para empezar sin historial.

## Contratos y límites

**Instalación.** Gear descarga [YTK v0.1.14](https://github.com/lucasjaviluna/your-team-knowledge/releases/tag/v0.1.14) para Linux x64, Windows x64 y macOS ARM64. El instalador verifica SHA-256 del paquete, firma Ed25519 del manifiesto, huella de la clave aprobada, versión, plataforma, esquema y protocolo. Rechaza firmas efímeras, archivos adicionales y nombres inesperados. Ante errores de transporte puede repetir el GET hasta tres intentos en total, con un máximo de 90 segundos para la descarga completa. El canal alternativo identifica el mismo activo por ID en GitHub. Cada actualización de versión o clave requiere revisar los valores fijados en `internal/memory/install.go`.

La instalación gestionada tiene precedencia sobre PATH. Un ejecutable ya instalado requiere confianza explícita del usuario. Gear registra su hash al habilitarlo y lo vuelve a comprobar antes de cada ejecución. Un binario externo detectado por PATH no recibe una certificación de origen por el mero hecho de estar instalado. Gear no sobrescribe binarios existentes.

**Almacenamiento.** Tras la confirmación se compara la propuesta vigente con la revisada y se ejecutan `init --dry-run`, `init --confirm --expect create|reuse` y `storage-doctor` con alcance explícito. Una base registrada que falta o resulta incompatible requiere revisar la instalación o restaurar un backup. No se reemplaza ni se migra automáticamente.

**Recuperación.** Gear consulta hasta cuatro términos independientes mediante `memory_search` y conserva hasta tres entradas activas sin duplicados. El JSON de títulos y contenidos admite 3072 bytes. Si el contexto completo excede el presupuesto se omiten las notas. La consulta automática dispone de dos segundos. Se ejecuta una vez por turno elegible de workspace. La clasificación, las consultas sin workspace, los benchmarks, los diagnósticos y el turno con evidencia de recuperación quedan excluidos. Las notas se incluyen como datos de usuario sin permisos, fuera de las instrucciones de desarrollador, el historial persistente y la compactación.

**Guardado.** Una operación MCP por stdio dispone de seis segundos. Cada escritura usa `memory_session_start`, `memory_save` y `memory_session_finish` en el mismo proceso independiente. La nota lleva la etiqueta `gear-session:ID`. La sesión local guarda el último identificador externo confirmado. Ante una interrupción, buscá la nota antes de volver a guardarla. No se repiten escrituras automáticamente. Borrar una sesión local conserva las notas en YTK.

## Aceptación manual

1. Sin YTK, completá un turno y reanudalo desde otra ejecución de Gear.
2. Instalá o reutilizá YTK. Cancelá una propuesta y comprobá que no se active. Después confirmá la activación y verificá el diagnóstico.
3. Guardá una nota sintética, buscala y observá qué ocurre en una tarea nueva con el mismo perfil. Verificá por separado que un cambio de perfil requiera consentimiento.
4. Desactivá la integración, cerrá Gear y volvé a abrir el proyecto. Confirmá que el chat opere sin consultas y que al reactivar se proponga reutilizar la base y vuelva a aparecer la nota.
5. En un entorno de prueba, comprobá que un binario ausente produzca un aviso y que el turno local pueda completarse. Registrá SO, versión, modelo, modalidad y resultado sin secretos.

La [prueba de integración](../.github/workflows/ytk.yml) descarga el binario firmado, usa carpetas temporales y un proveedor de modelo controlado. La suite normal funciona sin descargar YTK. Para repetir la integración, definí `GEAR_TEST_SIGNED_YTK=1` en la terminal de prueba y ejecutá `go test -count=1 -run '^TestSignedYTK' ./internal/memory ./internal/tui`.
