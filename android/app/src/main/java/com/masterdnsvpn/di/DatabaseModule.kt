package com.masterdnsvpn.di

import android.content.Context
import androidx.room.Room
import com.masterdnsvpn.profile.AppDatabase
import com.masterdnsvpn.profile.MIGRATION_1_2
import com.masterdnsvpn.profile.MIGRATION_2_3
import com.masterdnsvpn.profile.MIGRATION_3_4
import com.masterdnsvpn.profile.MIGRATION_4_5
import com.masterdnsvpn.profile.MIGRATION_5_6
import com.masterdnsvpn.profile.MIGRATION_6_7
import com.masterdnsvpn.profile.MIGRATION_7_8
import com.masterdnsvpn.profile.MIGRATION_8_9
import com.masterdnsvpn.profile.MIGRATION_9_10
import com.masterdnsvpn.profile.MIGRATION_10_11
import com.masterdnsvpn.profile.MIGRATION_11_12
import com.masterdnsvpn.profile.MIGRATION_12_13
import com.masterdnsvpn.profile.MIGRATION_13_14
import com.masterdnsvpn.profile.MIGRATION_14_15
import com.masterdnsvpn.profile.MIGRATION_15_16
import com.masterdnsvpn.profile.MIGRATION_16_17
import com.masterdnsvpn.profile.MetaProfileDao
import com.masterdnsvpn.profile.ProfileDao
import com.masterdnsvpn.profile.ResolverListDao
import com.google.gson.Gson
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
object DatabaseModule {

    @Provides
    @Singleton
    fun provideDatabase(@ApplicationContext ctx: Context): AppDatabase {
        return Room.databaseBuilder(
            ctx,
            AppDatabase::class.java,
            "masterdnsvpn.db",
        ).addMigrations(MIGRATION_1_2, MIGRATION_2_3, MIGRATION_3_4, MIGRATION_4_5, MIGRATION_5_6, MIGRATION_6_7, MIGRATION_7_8, MIGRATION_8_9, MIGRATION_9_10, MIGRATION_10_11, MIGRATION_11_12, MIGRATION_12_13, MIGRATION_13_14, MIGRATION_14_15, MIGRATION_15_16, MIGRATION_16_17).fallbackToDestructiveMigration().build()
    }

    @Provides
    fun provideProfileDao(db: AppDatabase): ProfileDao = db.profileDao()

    @Provides
    fun provideMetaProfileDao(db: AppDatabase): MetaProfileDao = db.metaProfileDao()

    @Provides
    fun provideResolverListDao(db: AppDatabase): ResolverListDao = db.resolverListDao()

    @Provides
    @Singleton
    fun provideGson(): Gson = Gson()
}