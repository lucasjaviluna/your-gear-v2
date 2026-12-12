# ADR 0001 — Fundamentos de Your Gear V2

Fecha: 2026-12-12. Estado: dirección aceptada por el usuario; detalles técnicos propuestos hasta validación.

## Contexto
V1 evidenció la necesidad de mejorar onboarding y TUI, controlar el runtime y conservar la posibilidad de usar suscripciones. Se inicia un repositorio independiente.

## Decisiones
- Go como lenguaje principal y agent loop propio; BYO Coding Agent como referencia educativa, no dependencia obligatoria.
- API key y suscripción autorizada desde H0. No reutilizar credenciales de clientes privados ni hacer fallback de facturación automático.
- TUI nativa con Bubble Tea/Bubbles/Lip Gloss y CLI Cobra como selección inicial a validar.
- YTK y MCP opcionales, sin acoplar el core a su implementación.
- Persistencia local, perfiles de auth, eventos y permisos como límites explícitos.
- Incrementos pequeños y verificables; documentación y UX desde H0.

## Alternativas
Reutilizar Pi como runtime obligatorio reduciría esfuerzo inicial pero limitaría control e independencia. Rust aportaría control de recursos pero no es el stack elegido. Implementar OAuth no autorizado comprometería seguridad y términos; descartado. Adaptadores oficiales externos pueden coexistir sin sustituir el runtime propio.

## Consecuencias
Más responsabilidad sobre tool calling, streaming, contexto, recuperación y seguridad; validar el riesgo de suscripción temprano. Las dependencias exactas, driver SQLite, esquema, librerías auth, modelo inicial y métricas objetivo se deciden con evidencia. No se fija una licencia del repositorio en este ADR; confirmar explícitamente antes de distribución OSS y verificar elegibilidad del flujo OpenAI.

## Revisiones
H0: compatibilidad y autorización de ChatGPT; prueba real de tool calling; UX y seguridad del almacenamiento. Si falla, registrar ADR de revisión antes de modificar el alcance.
