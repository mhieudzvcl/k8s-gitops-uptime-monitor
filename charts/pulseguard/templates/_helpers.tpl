{{- define "pulseguard.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "pulseguard.labels" -}}
app.kubernetes.io/name: {{ include "pulseguard.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "pulseguard.secretName" -}}
{{- if .Values.externalSecrets.enabled -}}
{{ .Values.externalSecrets.secretName }}
{{- else -}}
pulseguard-local-secrets
{{- end -}}
{{- end -}}
