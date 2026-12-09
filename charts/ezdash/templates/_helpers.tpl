{{/* Chart name. */}}
{{- define "ezdash.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Fully qualified app name. */}}
{{- define "ezdash.fullname" -}}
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

{{- define "ezdash.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "ezdash.labels" -}}
helm.sh/chart: {{ include "ezdash.chart" . }}
{{ include "ezdash.selectorLabels" . }}
app.kubernetes.io/version: {{ .Values.image.tag | default .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.commonLabels }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{- define "ezdash.selectorLabels" -}}
app.kubernetes.io/name: {{ include "ezdash.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "ezdash.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "ezdash.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/* Image reference: digest wins over tag, tag defaults to appVersion. */}}
{{- define "ezdash.image" -}}
{{- if .Values.image.digest }}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest }}
{{- else }}
{{- printf "%s:%s" .Values.image.repository (.Values.image.tag | default .Chart.AppVersion) }}
{{- end }}
{{- end }}

{{/* Name of the ConfigMap with the config files, empty if there is none. */}}
{{- define "ezdash.configMapName" -}}
{{- if .Values.config.existingConfigMap }}
{{- .Values.config.existingConfigMap }}
{{- else if or .Values.config.files .Values.config.themes }}
{{- include "ezdash.fullname" . }}
{{- end }}
{{- end }}

{{- define "ezdash.configClaimName" -}}
{{- .Values.persistence.existingClaim | default (printf "%s-config" (include "ezdash.fullname" .)) }}
{{- end }}

{{- define "ezdash.dataClaimName" -}}
{{- .Values.persistence.data.existingClaim | default (printf "%s-data" (include "ezdash.fullname" .)) }}
{{- end }}
