<template>
    <div class="mx-auto" style="max-width: 800px">
        <h1 class="text-h5 mb-5">Snapshots</h1>

        <v-alert v-if="!ee" color="info" outlined text>Available in Coroot Enterprise Edition only.</v-alert>

        <template v-else>
            <p>
                A snapshot is the file a customer attached to a support ticket: the application view, logs, traces, and profiles for the selected time
                range. Download it from the ticket and open it here to browse the data exactly as the customer saw it.
            </p>

            <v-card v-if="importing" outlined class="pa-5 mb-5">
                <div class="mb-3">Opening the snapshot...</div>
                <v-progress-linear indeterminate />
            </v-card>

            <v-alert v-if="error" color="red" icon="mdi-alert-octagon-outline" outlined text>
                {{ error }}
            </v-alert>

            <v-form v-if="!importing" @submit.prevent="upload">
                <div class="d-flex" style="gap: 8px">
                    <v-file-input v-model="file" accept=".gz" placeholder="coroot-snapshot-*.json.gz" outlined dense hide-details single-line />
                    <v-btn color="primary" height="40" :disabled="!file" @click="upload">Open</v-btn>
                </div>
            </v-form>

            <h2 class="text-h6 mt-10 mb-3">Opened snapshots</h2>
            <v-simple-table dense>
                <thead>
                    <tr>
                        <th>Ticket</th>
                        <th>Application</th>
                        <th>Time range</th>
                        <th>Opened</th>
                        <th style="width: 60px"></th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="s in snapshots" :key="s.id">
                        <td>
                            <a v-if="$utils.isHttpUrl(s.ticket_url)" :href="s.ticket_url" target="_blank">{{ s.ticket_id }}</a>
                            <template v-else>{{ s.ticket_id || '—' }}</template>
                        </td>
                        <td>
                            <router-link :to="link(s)">{{ $utils.appId(s.meta.application_id).name }}</router-link>
                        </td>
                        <td class="text-no-wrap">{{ format(s.meta.from) }} – {{ format(s.meta.to) }}</td>
                        <td class="text-no-wrap">{{ format(s.created_at) }} by {{ s.created_by }}</td>
                        <td>
                            <v-btn icon small @click="del(s)"><v-icon small>mdi-trash-can-outline</v-icon></v-btn>
                        </td>
                    </tr>
                    <tr v-if="!snapshots.length">
                        <td colspan="5" class="grey--text text-center">No snapshots opened yet</td>
                    </tr>
                </tbody>
            </v-simple-table>
        </template>
    </div>
</template>

<script>
export default {
    data() {
        return {
            file: null,
            importing: false,
            error: '',
            snapshots: [],
        };
    },

    computed: {
        ee() {
            return this.$coroot.edition === 'Enterprise';
        },
    },

    mounted() {
        if (this.ee) {
            this.get();
        }
    },

    methods: {
        get() {
            this.$api.snapshots((data, error) => {
                if (error) {
                    this.error = error;
                    return;
                }
                this.snapshots = data || [];
            });
        },
        link(s) {
            return {
                name: 'overview',
                params: { projectId: s.project_id, view: 'applications', id: s.meta.application_id },
                query: { from: s.meta.from, to: s.meta.to },
            };
        },
        upload() {
            this.importing = true;
            this.error = '';
            this.$api.uploadSnapshot(this.file, (data, error) => {
                this.importing = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.$events.emit('projects');
                this.$router.push(this.link(data)).catch((err) => err);
            });
        },
        del(s) {
            this.error = '';
            this.$api.delSnapshot(s.id, (data, error) => {
                if (error) {
                    this.error = error;
                    return;
                }
                this.$events.emit('projects');
                this.get();
            });
        },
        format(ts) {
            return this.$format.date(ts, '{MMM} {DD}, {HH}:{mm}');
        },
    },
};
</script>
