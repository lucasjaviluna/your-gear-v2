# Revisión de Go

Al revisar un cambio, identificá primero el comportamiento que debería conservarse. Buscá un caso reproducible para cada posible regresión y señalá qué evidencia falta.

Prestá atención a la cancelación de operaciones, al cierre de recursos y a los efectos que podrían repetirse después de una interrupción. Separá los problemas observados de los riesgos que todavía requieren una prueba.

Ordená los hallazgos por impacto. Para cada uno, incluí archivo, función, consecuencia y una prueba de regresión breve. Si no encontrás problemas, indicá qué escenarios pudiste comprobar.
