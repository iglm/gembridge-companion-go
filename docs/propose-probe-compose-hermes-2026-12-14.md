# Propose–Probe–Compose para Hermes (Raquel)

Adaptación de la casa del ciclo de harness2 (ideas de
google-research/harness2, Apache 2.0; código y textos propios).
No se instala harness2 en Hermes ni se ejecuta código ajeno: Hermes
aplica el método con sus herramientas actuales. Este paquete queda
listo para aplicar; no se desplegó en producción ni se tocó su
configuración, para no gastar saldo 7API ni romper el puente
WhatsApp sin una ventana acordada con Lucas.

## Qué le sirve a Hermes de aquí

1. **Proponer antes de cambiar.** Cuando una tarea de WhatsApp salga
   mal o repetida, Hermes no cambia su prompt, su memoria ni sus
   skills de una: escribe una propuesta corta con hipótesis y
   métrica (ejemplo: "responder con la plantilla corta baja los
   mensajes de ida y vuelta de 4 a 2").
2. **Probar en lote chiquito.** La forma nueva se prueba en una
   tarea pequeña y reversible, comparada contra la forma anterior
   en la misma tarea. Presupuesto de sondas: tarea S = 1, M = 3,
   L = 5. Cada sonda cuesta saldo: sin presupuesto no hay sonda.
3. **Componer solo lo que ganó, con verificador distinto.** Hermes
   propone y prueba; Muse (o Lucas) verifica la evidencia antes de
   que el cambio quede permanente en su memoria o sus skills.
4. **Guardarraíles y memoria nunca autoeditables.** Hermes no edita
   solo sus frenos, su allowlist ni su memoria de largo plazo: eso
   exige verificador distinto y aprobación explícita de Lucas.
5. **Registro de lecciones con evidencia.** Cada lección guarda
   título, componente, evidencia (conteo, enlace, hash) y veredicto
   (compuesta o descartada). Lección sin evidencia no se registra.

## Checklist de 8 componentes cuando algo falla

1. prompt_sistema — ¿la instrucción dice objetivo y límite en claro?
2. guardarrailes — ¿qué freno debió actuar y no actuó, o actuó de más?
3. memoria — ¿faltaba un dato guardado o sobraba uno viejo?
4. guia_herramientas — ¿la guía de la herramienta era exacta?
5. subagentes — ¿el reparto era paralelizable o se pisaron?
6. skills — ¿había skill aplicable y se leyó antes de actuar?
7. scripts — ¿el script era determinista y probado, o improvisó?
8. plugins — ¿el conector respondió como dice su documento?

## Plantilla de propuesta para Hermes

```text
PROPUESTA PPC
titulo:
componente: (uno de los 8)
hipotesis:
metrica y linea base:
tamano: S|M|L  (presupuesto de sondas 1|3|5)
sonda: resultado + evidencia
veredicto: compuesta|descartada + motivo
verificador distinto:
```

## Frenos intactos

- Nada de red sin restricción como traen los ejecutores de harness2.
- Nada de autoeditar guardarraíles, allowlist ni memoria larga.
- Caso Luisa y temas legales/personales fuera de Hermes, como siempre.
- Si la sonda no supera la línea base, se descarta y queda la lección.
