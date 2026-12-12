# Your Gear V2

> Harness agéntico local, extensible y seguro, escrito en Go.

**Estado:** H0.A y H0.B implementados. La CLI admite el proveedor simulado y perfiles OpenAI con API key. La validación con una cuenta real y la modalidad de suscripción siguen pendientes.

Your Gear V2 busca ofrecer a desarrolladores una experiencia de coding agent fluida, con control sobre modelos, herramientas, permisos, contexto, memoria y consumo. El motor agéntico será propio; Pi, Node.js y otros harness no serán dependencias obligatorias.

## Probar con el proveedor simulado

Con Go 1.26.4 o superior, ejecutá `go run ./cmd/gear` desde una terminal interactiva. Para usar el comando `gear` de los ejemplos siguientes, instalalo con `go install ./cmd/gear` y agregá el directorio de binarios de Go al PATH.

- Escribí un mensaje y presioná **Enter**. La respuesta simulada aparece por fragmentos.
- Presioná **Esc** mientras se genera para cancelar. Después podés enviar otro mensaje.
- Usá **Re Pág** y **Av Pág** para recorrer el historial. Salí con **Ctrl+C**.

El proveedor simulado funciona sin credenciales y sin llamadas de red. El historial se mantiene en memoria durante la ejecución. Para consultar la ayuda sin abrir la TUI, usá `go run ./cmd/gear --help`.

## Usar OpenAI con API key

1. Creá un perfil con `gear profiles add trabajo --model MODELO`, reemplazando `MODELO` por un identificador habilitado para Responses en tu proyecto de OpenAI.
2. Ejecutá `gear login --profile trabajo` e ingresá la API key en el campo oculto. OpenAI verifica que la clave pueda consultar el modelo antes de guardarla en el keyring.
3. Ejecutá `gear --profile trabajo` y enviá un mensaje. La TUI muestra el perfil, la modalidad, el modelo y los tokens que OpenAI informa. La conversación usa la facturación por API de ese proyecto.

Usá `gear profiles list` para ver los perfiles. Cada perfil tiene un modelo fijo. Para elegir otro, creá y seleccioná otro perfil explícitamente. Si el keyring está deshabilitado o bloqueado, `gear --profile trabajo --ephemeral` solicita una clave para esa ejecución. Repetí `gear login --profile trabajo` para rotar la clave. `gear logout --profile trabajo` borra la copia local y conserva el perfil. Para revocarla en origen, usá el panel del proyecto.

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
| [Roadmap](docs/roadmap.md) | Hitos 0–14, entregables, criterios y dependencias |
| [Calidad y evaluación](docs/quality.md) | Pruebas, seguridad, métricas y releases |
| [Decisiones](docs/decisions/0001-foundations.md) | Fundamentos aceptados y propuestas abiertas |

Referencia educativa: [Build Your Own Coding Agent](https://www.byoharness.dev/). Proyecto independiente de Your Gear V1.

## Contribución y estado

Cada incremento tendrá un PR, pruebas reproducibles y actualización del roadmap cuando corresponda. H0.C incorpora OAuth de ChatGPT y diagnóstico. El Hito 0 completo incluye la validación de la ruta de suscripción antes de comprometer el resto de la implementación.
