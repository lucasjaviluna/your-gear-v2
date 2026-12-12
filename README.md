# Your Gear V2

> Harness agéntico local, extensible y seguro, escrito en Go.

**Estado:** H0.A implementado. La CLI inicia una TUI con un proveedor simulado local. La autenticación y la inferencia real siguen pendientes.

Your Gear V2 busca ofrecer a desarrolladores una experiencia de coding agent fluida, con control sobre modelos, herramientas, permisos, contexto, memoria y consumo. El motor agéntico será propio; Pi, Node.js y otros harness no serán dependencias obligatorias.

## Probar H0.A

Con Go 1.26 o superior, ejecutá `go run ./cmd/gear` desde una terminal interactiva. También podés compilar el ejecutable con `go build ./cmd/gear`.

- Escribí un mensaje y presioná **Enter**. La respuesta simulada aparece por fragmentos.
- Presioná **Esc** mientras se genera para cancelar. Después podés enviar otro mensaje.
- Usá **Re Pág** y **Av Pág** para recorrer el historial. Salí con **Ctrl+C**.

El proveedor simulado funciona sin credenciales y sin llamadas de red. El historial se mantiene en memoria durante la ejecución. Para consultar la ayuda sin abrir la TUI, usá `go run ./cmd/gear --help`.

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

Cada incremento tendrá un PR, pruebas reproducibles y actualización del roadmap cuando corresponda. H0.B incorpora perfiles, keyring y API key de OpenAI. El Hito 0 completo incluye la validación de la ruta de suscripción antes de comprometer el resto de la implementación.
