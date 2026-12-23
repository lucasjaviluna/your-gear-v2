# H12 · Fallos y recuperación

Cuando un proveedor responde HTTP 502, 503 o 504, Gear reintenta la consulta hasta dos veces, con esperas de 200 y 400 ms. La TUI muestra cada reintento. Las esperas respetan la cancelación y el plazo del turno.

El reintento ocurre si la consulta todavía no recibió texto, uso ni llamadas a herramientas. No se repite una respuesta parcial. Los resultados de herramientas anteriores permanecen en el historial del turno y no se vuelven a ejecutar. Gear conserva los checkpoints y registra cada nueva solicitud. Si el registro falla, interrumpe el turno antes de otro intento. La cuota consumida por intentos fallidos puede ser desconocida, por lo que el total de tokens queda como desconocido.

Los errores de autenticación, permisos, cuota y otros estados HTTP terminan el turno. Un 429 puede indicar una cuota agotada, por eso requiere revisión antes de volver a intentar. Las fallas de red o cortes de stream no se repiten automáticamente. Un reintento puede generar consumo adicional aunque el proveedor no informe su uso.

## Recuperación de interrupciones

Al reabrir Gear, **F2** muestra las sesiones que requieren revisión. Inspeccioná las operaciones y el estado del workspace antes de continuar. Si una operación quedó en ejecución sin resultado confirmado, su efecto es incierto. Una aprobación histórica no autoriza una nueva operación. La continuación es explícita y el sistema no reproduce herramientas automáticamente. Ver [sesiones](sessions.md).

## Verificación

Las pruebas automáticas cubren respuestas temporales, límite de intentos, cancelación durante la espera, errores permanentes, respuesta parcial, uso parcial, fallo del checkpoint y una escritura aprobada seguida de error del proveedor. Las pruebas existentes cubren interrupciones y reapertura de SQLite, permisos, aislamiento de sesiones y concurrencia de subagentes. Ejecutá `go test -race ./...` en Linux o macOS y `go test ./...` en Windows.

Para aceptación manual, usá una copia de un proyecto y un proveedor de prueba que pueda devolver 503. Verificá el aviso de reintento y cancelá durante la espera. Después aprobá un cambio, interrumpí el proceso y revisá la sesión con F2. Registrá el estado de archivos y operaciones antes de continuar. Las validaciones con proveedores reales siguen pendientes.
