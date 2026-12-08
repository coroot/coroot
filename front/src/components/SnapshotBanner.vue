<template>
    <v-alert v-if="error" color="red" icon="mdi-alert-octagon-outline" outlined text class="mb-4">
        {{ error }}
    </v-alert>
    <v-alert v-else-if="loading" color="primary" icon="mdi-camera-outline" outlined text class="mb-4">
        {{ preview ? 'Collecting the snapshot, this can take a minute...' : 'Loading the snapshot...' }}
        <v-progress-linear indeterminate class="mt-2" />
    </v-alert>
    <v-alert v-else-if="meta" color="primary" icon="mdi-camera-outline" outlined text class="mb-4">
        <div class="d-sm-flex align-center" style="gap: 8px">
            <div class="flex-grow-1">
                <div>
                    {{ snapshot.preview ? 'Review of the snapshot of' : 'Snapshot of' }} <b>{{ $utils.appId(meta.application_id).name }}</b>
                    <template v-if="snapshot.ticket_id">
                        from ticket
                        <a v-if="$utils.isHttpUrl(snapshot.ticket_url)" :href="snapshot.ticket_url" target="_blank">{{ snapshot.ticket_id }}</a>
                        <template v-else>{{ snapshot.ticket_id }}</template>
                    </template>
                    <span class="grey--text"> ({{ format(meta.from) }} – {{ format(meta.to) }})</span>
                </div>
                <div v-if="snapshot.preview" class="caption">
                    This is exactly what the support team will see; nothing has been sent yet. Go back to the application to download the snapshot or
                    create the ticket. The snapshot is collected again when sent or downloaded.
                </div>
                <div v-else class="caption">
                    Recorded by {{ meta.created_by || 'a customer' }} in project "{{ meta.project }}"<template v-if="version">
                        with Coroot {{ version }}</template
                    >. Only the recorded data is available: changing the time range or running new queries has no effect.
                </div>
                <div v-if="meta.warnings && meta.warnings.length" class="caption">Not collected: {{ meta.warnings.join('; ') }}.</div>
            </div>
            <div class="d-flex flex-column" style="gap: 8px">
                <v-btn outlined small :to="appLink">Open application</v-btn>
                <v-btn v-if="meta.rca" outlined small :to="link('anomalies')">RCA report</v-btn>
                <v-btn v-if="meta.db_changes" outlined small :to="dbChangesLink">DB changes ({{ meta.db_changes }})</v-btn>
            </div>
        </div>
    </v-alert>
</template>

<script>
export default {
    props: {
        projectId: String,
    },

    data() {
        return {
            snapshot: null,
            loading: false,
            error: '',
        };
    },

    computed: {
        preview() {
            return this.projectId.startsWith('snapshot-preview-');
        },
        meta() {
            return this.snapshot ? this.snapshot.meta : null;
        },
        version() {
            const v = this.meta.coroot_version;
            return v && v !== 'unknown' ? v : '';
        },
        appLink() {
            return this.link('applications');
        },
        dbChangesLink() {
            return {
                name: 'overview',
                params: { projectId: this.projectId, view: 'logs', id: undefined, report: undefined },
                query: { from: this.meta.from, to: this.meta.to, query: this.meta.db_changes_query },
            };
        },
    },

    mounted() {
        this.get();
    },

    watch: {
        projectId() {
            this.get();
        },
    },

    methods: {
        link(view) {
            return {
                name: 'overview',
                params: { projectId: this.projectId, view, id: this.meta.application_id, report: undefined },
                query: { from: this.meta.from, to: this.meta.to },
            };
        },
        get() {
            this.snapshot = null;
            this.error = '';
            this.loading = true;
            this.$emit('loaded', false);
            this.$api.getSnapshot(this.projectId, (data, error) => {
                this.loading = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.snapshot = data;
                this.$emit('loaded', true);
                const { view, id } = this.$route.params;
                const known = view === 'logs' || (id && ['applications', 'nodes', 'anomalies'].includes(view));
                if (!known) {
                    this.$router.replace(this.appLink).catch((err) => err);
                }
            });
        },
        format(ts) {
            return this.$format.date(ts, '{MMM} {DD}, {HH}:{mm}');
        },
    },
};
</script>

<style scoped>
.v-alert:deep(.v-alert__icon) {
    align-self: center;
}
</style>
