# Proveedores y autenticación

Requisito: soportar API key y acceso por suscripción autorizado desde el Hito 0, sin depender obligatoriamente de otro harness.

## Matriz inicial (no implementada)

| Proveedor | API key | Suscripción / ruta |
|---|---|---|
| OpenAI | Responses API oficial | Sign in with ChatGPT para OSS/local; validar elegibilidad y capacidades H0 |
| GitHub Copilot | BYOK según SDK | SDK oficial, motor externo opcional H5 |
| Anthropic | API oficial | No ofrecer login Claude.ai de terceros; restricciones explícitas |
| Gemini | API oficial, evaluar H5 | No comprometida; verificar autorización específica |
| OpenRouter | API key, evaluar H5 | No comprometida |
| Ollama | Local, credenciales según instalación | No requiere suscripción al ejecutar localmente |

Fuentes oficiales (consultadas 2026-12-12):
- [OpenAI: ChatGPT plan usage para OSS/local](https://developers.openai.com/siwc/token-sharing-open-source)
- [GitHub: autenticación del SDK](https://docs.github.com/en/copilot/how-tos/copilot-sdk/auth/authenticate)
- [Anthropic: legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)

## OpenAI
La documentación de OpenAI contempla inferencia elegible mediante Responses API con autorización del plan de ChatGPT para apps OSS/locales. No otorga acceso a chats personales. El soporte documentado no demuestra que nuestro cliente ya funcione ni que todo modelo o endpoint sea elegible.

H0: implementar registro OAuth conforme al flujo oficial, identidad de host estable y opaca (ext_agent_host_id), scopes mínimos, selección de workspace y consentimiento. Usar PKCE y state según las especificaciones oficiales; callback loopback seguro si admitido. Guardar identificadores y credenciales de forma separada, respetar expiración, rotación, renovación y revocación. Verificar scopes, headers, registro, endpoints y catálogo en las guías actuales durante implementación; no reutilizar client IDs ajenos.

Mantener transportes diferenciados si las modalidades requieren headers o parámetros distintos. API key utiliza la API oficial y no hereda autorización de suscripción.

## Perfiles y secretos
- Perfil = ID local, proveedor, modalidad, cuenta/workspace cuando corresponda, referencia de secreto y modelo seleccionado.
- Keyring nativo de Windows/macOS/Linux; si no está disponible, explicar y permitir reintento o uso efímero. No guardar secretos en texto plano por defecto.
- No pasar secretos a prompts, logs, herramientas, MCP, memoria ni subprocesos innecesarios.
- Configuración sin secretos, escritura atómica; logout local y revocación cuando esté soportada.
- Serializar refresh concurrentes por perfil; ante expiración irrecuperable pedir reautorización.
- No extraer tokens de clientes privados ni imitar sus protocolos.
- No cambiar a API key, otra cuenta o modelo con diferente costo sin confirmación. No reintentar indefinidamente un 401/403/429; explicar límites y alternativas.

## Gate de aceptación H0
Validar con cuentas reales autorizadas, sin publicar credenciales:
1. Inicio de sesión y conversación con streaming con API key.
2. Inicio de sesión ChatGPT, consentimiento, persistencia y conversación con streaming sin API key configurada para ese perfil.
3. Tool calling estructurado: recibir llamada de prueba, devolver resultado correlacionado, obtener respuesta final (herramienta inocua de prueba).
4. Reinicio y renovación, cancelación del login, credenciales revocadas y reautenticación.
5. Modelo no elegible, errores de red, límites del plan y ausencia de keyring: error claro con salida/reintento.
6. Evidencia de modalidad utilizada y ausencia de fallback silencioso; tokens si se informan, desconocidos en otro caso.
7. Registrar versiones, resultados y restricciones; comprobar términos vigentes.

Si la ruta directa no supera el gate, marcar H0 bloqueado o ajustar explícitamente el alcance con decisión documentada. Un adaptador oficial externo puede evaluarse como alternativa, pero no se presentará como equivalente a inferencia directa ni se dará por validada la suscripción.
