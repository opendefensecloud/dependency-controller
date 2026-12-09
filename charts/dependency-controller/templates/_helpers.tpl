{{- define "dependency-controller.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "dependency-controller.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "dependency-controller.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "dependency-controller.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "dependency-controller.selectorLabels" -}}
app.kubernetes.io/name: {{ include "dependency-controller.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: controller
{{- end }}

{{/*
Image reference from an image values block (registry, repository, tag, digest).
Call with (dict "image" .Values.controller.image "chart" .Chart).

- registry set: it replaces the registry host in repository, or is prepended
  when repository has none. A first path segment counts as a host if it
  contains "." or ":", is "localhost", or has uppercase letters, as in
  Docker image references.
- registry empty: repository is used as-is (the pre-registry behaviour).
- digest set: <name>@<digest>, tag ignored. Otherwise <name>:<tag>, where tag
  defaults to the chart's appVersion.
*/}}
{{- define "dependency-controller.image" -}}
{{- $image := .image -}}
{{- $name := $image.repository -}}
{{- if $image.registry -}}
{{- $parts := splitList "/" $name -}}
{{- $first := first $parts -}}
{{- if and (gt (len $parts) 1) (or (contains "." $first) (contains ":" $first) (eq $first "localhost") (ne (lower $first) $first)) -}}
{{- $name = join "/" (rest $parts) -}}
{{- end -}}
{{- $name = printf "%s/%s" (trimSuffix "/" $image.registry) $name -}}
{{- end -}}
{{- if $image.digest -}}
{{- if not (regexMatch "^[a-z0-9]+([+._-][a-z0-9]+)*:[a-zA-Z0-9=_-]+$" $image.digest) -}}
{{- fail (printf "image digest %q is not a valid digest, expected e.g. sha256:<hex>" $image.digest) -}}
{{- end -}}
{{- printf "%s@%s" $name $image.digest -}}
{{- else -}}
{{- printf "%s:%s" $name (toString ($image.tag | default .chart.AppVersion)) -}}
{{- end -}}
{{- end }}

{{- define "dependency-controller.serviceAccountName" -}}
{{- if .Values.controller.serviceAccount.create }}
{{- default (include "dependency-controller.fullname" .) .Values.controller.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.controller.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Webhook helpers
*/}}

{{- define "dependency-controller.webhook.fullname" -}}
{{- printf "%s-webhook" (include "dependency-controller.fullname" .) }}
{{- end }}

{{- define "dependency-controller.webhook.selectorLabels" -}}
app.kubernetes.io/name: {{ include "dependency-controller.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: webhook
{{- end }}

{{- define "dependency-controller.webhook.serviceAccountName" -}}
{{- if .Values.webhook.serviceAccount.create }}
{{- default (include "dependency-controller.webhook.fullname" .) .Values.webhook.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.webhook.serviceAccount.name }}
{{- end }}
{{- end }}

{{- define "dependency-controller.webhook.tlsSecretName" -}}
{{- if .Values.webhook.tls.existingSecret }}
{{- .Values.webhook.tls.existingSecret }}
{{- else }}
{{- printf "%s-tls" (include "dependency-controller.webhook.fullname" .) }}
{{- end }}
{{- end }}

{{- define "dependency-controller.webhook.serviceFQDN" -}}
{{ include "dependency-controller.webhook.fullname" . }}.{{ .Release.Namespace }}.svc
{{- end }}
