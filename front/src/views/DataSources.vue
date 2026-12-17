<template>
    <div style="max-width: 800px">
        <v-progress-linear v-if="loading" indeterminate height="2" color="success" />
        <v-alert v-if="error" color="red" icon="mdi-alert-octagon-outline" outlined text>
            {{ error }}
        </v-alert>
        <template v-if="info">
            <template v-if="info.type === 'remote_coroot'">
                <v-alert color="primary" outlined text>
                    This project reads its metrics, logs, traces and profiles from the remote Coroot at <b>{{ info.remote }}</b
                    >, as set in the configuration file.
                </v-alert>
            </template>
            <template v-else-if="info.type === 'member_projects'">
                <v-alert color="primary" outlined text>
                    This multicluster project reads the data sources of its member projects:
                    <b>{{ (info.members || []).join(', ') }}</b
                    >.
                </v-alert>
            </template>
            <template v-else>
                <v-alert v-if="info.global" color="primary" outlined text>
                    The data source of this project is set in the configuration and can't be changed through the UI.
                </v-alert>
                <v-select
                    v-model="type"
                    :items="types"
                    label="Data source"
                    outlined
                    dense
                    hide-details
                    class="my-4"
                    :disabled="info.global || loading"
                    @change="save"
                />
                <div class="subtitle-1">Refresh interval</div>
                <div class="caption">
                    How often Coroot queries the metrics. It must not be shorter than the agents' scrape interval (or the Prometheus
                    <var>scrape_interval</var>).
                    <template v-if="info.refresh_interval_global">It is set in the configuration and can't be changed through the UI.</template>
                </div>
                <v-select
                    v-model="refresh_interval"
                    :items="refreshIntervals"
                    outlined
                    dense
                    :menu-props="{ offsetY: true }"
                    :disabled="info.refresh_interval_global || loading"
                    @change="save"
                />
                <template v-if="type === 'prometheus_clickhouse'">
                    <h2 class="text-h6 mt-6 mb-2">
                        Prometheus (metrics)
                        <a href="https://docs.coroot.com/configuration/prometheus" target="_blank">
                            <v-icon small>mdi-information-outline</v-icon>
                        </a>
                    </h2>
                    <IntegrationPrometheus />
                </template>
                <template v-if="type === 'prometheus_clickhouse' || type === 'clickhouse'">
                    <h2 class="text-h6 mt-6 mb-2">
                        ClickHouse ({{ type === 'clickhouse' ? 'metrics, logs, traces and profiles' : 'logs, traces and profiles' }})
                        <a href="https://docs.coroot.com/configuration/clickhouse" target="_blank">
                            <v-icon small>mdi-information-outline</v-icon>
                        </a>
                    </h2>
                    <IntegrationClickhouse />
                </template>
            </template>
        </template>
    </div>
</template>

<script>
import IntegrationPrometheus from './IntegrationPrometheus.vue';
import IntegrationClickhouse from './IntegrationClickhouse.vue';

export default {
    components: { IntegrationPrometheus, IntegrationClickhouse },

    data() {
        return {
            type: '',
            refresh_interval: 0,
            info: null,
            loading: false,
            error: '',
            types: [
                { value: 'prometheus_clickhouse', text: 'Prometheus + ClickHouse' },
                { value: 'clickhouse', text: 'ClickHouse only' },
            ],
        };
    },

    mounted() {
        this.get();
    },

    computed: {
        refreshIntervals() {
            const res = [5000, 10000, 15000, 30000, 60000];
            if (this.refresh_interval && !res.includes(this.refresh_interval)) {
                res.push(this.refresh_interval);
                res.sort((a, b) => a - b);
            }
            return res.map((v) => ({ value: v, text: v / 1000 + ' seconds' }));
        },
    },

    methods: {
        get() {
            this.loading = true;
            this.error = '';
            this.$api.getIntegrations('data_source', (data, error) => {
                this.loading = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.type = data.type;
                this.refresh_interval = data.refresh_interval;
                this.info = data.info;
            });
        },
        save() {
            this.loading = true;
            this.error = '';
            this.$api.saveIntegrations('data_source', 'save', { type: this.type, refresh_interval: this.refresh_interval }, (data, error) => {
                this.loading = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.$events.emit('refresh');
                this.get();
            });
        },
    },
};
</script>
